package order_test

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/order"
)

func count(t *testing.T, pool *pgxpool.Pool, query string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestPay(t *testing.T) {
	svc, pool := setup(t)
	repo := order.NewPostgresRepository(pool)
	ctx := t.Context()
	o, err := svc.Place(ctx, rina, order.PlaceInput{TicketTypeID: 4,
		Quantity: 2}, "")
	if err != nil {
		t.Fatal(err)
	}
	pay := func(id string, orderID, amount int) bool {
		t.Helper()
		accepted, err := repo.Pay(ctx, order.Payment{ID: id,
			OrderID: orderID, Amount: amount})
		if err != nil {
			t.Fatal(err)
		}
		return accepted
	}
	if pay("kurang", o.ID, 1000) {
		t.Error("jumlah yang salah diterima")
	}
	// Sepuluh kabar kembar bersamaan: satu pelunasan, satu event.
	var wg sync.WaitGroup
	var accepted atomic.Int64
	for range 10 {
		wg.Go(func() {
			if pay("pay_1", o.ID, 500000) {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	got, _ := svc.Get(ctx, o.ID, rina)
	if accepted.Load() != 10 || got.Status != "paid" ||
		len(got.Tickets) != 2 || got.Deadline != (order.Deadline{}) {
		t.Errorf("setelah dibayar: %+v, %d diterima", got,
			accepted.Load())
	}
	if n := count(t, pool, `SELECT count(*) FROM outbox
		WHERE key = 'order.paid'`); n != 1 {
		t.Errorf("%d event order.paid", n)
	}
	if pay("pay_2", o.ID, 500000) {
		t.Error("pembayaran kedua untuk pesanan yang sama diterima")
	}
	if err := svc.Cancel(ctx, o.ID, rina); !errors.Is(err,
		order.ErrNotCancellable) {
		t.Errorf("batal setelah dibayar: %v", err)
	}
	if pay("x", 99, 1) {
		t.Error("uang untuk pesanan yang tidak ada diterima")
	}
	// Setiap kabar dijawab, juga yang kembar dan yang ditolak. Pengirim
	// yang tidak mendapat jawaban tidak tahu nasib uangnya.
	if n := count(t, pool, `SELECT count(*) FROM outbox
		WHERE key = 'payment.decided'`); n != 13 {
		t.Errorf("%d jawaban", n)
	}

	// Pesanan gratis langsung lunas, dan masih dapat dibatalkan.
	free, err := svc.Place(ctx, rina, order.PlaceInput{TicketTypeID: 5,
		Quantity: 1}, "")
	if err != nil || free.Status != "paid" || len(free.Tickets) != 1 {
		t.Errorf("gratis: %+v, %v", free, err)
	}
	if err := svc.Cancel(ctx, free.ID, rina); err != nil {
		t.Error(err)
	}
}

func TestExpireAndExtend(t *testing.T) {
	svc, pool := setup(t)
	repo := order.NewPostgresRepository(pool)
	ctx := t.Context()
	in := order.PlaceInput{TicketTypeID: 4, Quantity: 2}
	o, err := svc.Place(ctx, rina, in, "")
	if err != nil {
		t.Fatal(err)
	}
	// age memundurkan batas waktu, seolah jamnya sudah maju.
	age := func(left time.Duration) {
		t.Helper()
		_, err := pool.Exec(ctx, `UPDATE orders SET expires_at = now() + $2
			WHERE id = $1`, o.ID, left)
		if err != nil {
			t.Fatal(err)
		}
	}
	extend := func() error {
		_, err := svc.Extend(ctx, o.ID, rina)
		return err
	}
	// Perpanjangan tidak memotong waktu yang masih lebih panjang.
	got, err := svc.Extend(ctx, o.ID, rina)
	if err != nil || got.Deadline.ExpiresIn < 29*60 {
		t.Errorf("perpanjangan pertama: %+v, %v", got.Deadline, err)
	}
	for range order.MaxExtensions - 1 {
		age(time.Minute)
		if got, err = svc.Extend(ctx, o.ID, rina); err != nil ||
			got.Deadline.ExpiresIn < 9*60 {
			t.Fatalf("perpanjangan: %+v, %v", got.Deadline, err)
		}
	}
	if got.Deadline.CanExtend || !errors.Is(extend(),
		order.ErrNotExtendable) {
		t.Error("perpanjangan kesebelas diizinkan")
	}
	if _, err := svc.Extend(ctx, o.ID, 1); !errors.Is(err,
		order.ErrOrderNotFound) {
		t.Errorf("diperpanjang orang lain: %v", err)
	}

	// Di masa tenggang kursinya belum dilepas; pembayaran diterima.
	expire := func(want int) {
		t.Helper()
		if n, err := repo.Expire(ctx, 100); n != want || err != nil {
			t.Errorf("Expire = %d, %v; seharusnya %d", n, err, want)
		}
	}
	age(-time.Minute)
	expire(0)
	age(-3 * time.Minute)
	expire(1)
	expire(0)
	types, _ := svc.TicketTypes(ctx, 2)
	if got, _ = svc.Get(ctx, o.ID, rina); got.Status != "expired" ||
		types[1].Left != 50 {
		t.Errorf("status %s, sisa %d", got.Status, types[1].Left)
	}
	// Uang yang datang terlambat ditolak, supaya dikembalikan.
	accepted, err := repo.Pay(ctx, order.Payment{ID: "telat",
		OrderID: o.ID, Amount: 500000})
	if accepted || err != nil {
		t.Errorf("bayar terlambat: %v, %v", accepted, err)
	}
}

func TestQueue(t *testing.T) {
	svc, pool := setup(t)
	repo := order.NewPostgresRepository(pool)
	ctx := t.Context()
	in := order.PlaceInput{TicketTypeID: 5, Quantity: 4} // kuota 30
	pool.Exec(ctx, `INSERT INTO users (email, name)
		SELECT i || '@mhs.example', 'Pembeli' FROM generate_series(5, 9) i`)
	var places []order.Request
	for i := range 9 {
		q, err := svc.Enqueue(ctx, 1+i, in, string(rune('a'+i)))
		if err != nil || q.Position != i+1 {
			t.Fatalf("masuk antrean: %+v, %v", q, err)
		}
		places = append(places, q)
	}
	again, err := svc.Enqueue(ctx, 1, in, "a")
	if err != nil || again.ID != places[0].ID {
		t.Errorf("kunci sama: %+v, %v", again, err)
	}
	other := order.PlaceInput{TicketTypeID: 5, Quantity: 1}
	if _, err := svc.Enqueue(ctx, 1, other, "a"); !errors.Is(err,
		order.ErrKeyReused) {
		t.Errorf("kunci sama, isi beda: %v", err)
	}
	if _, err := svc.Request(ctx, places[0].ID, 2); !errors.Is(err,
		order.ErrOrderNotFound) {
		t.Errorf("antrean orang lain: %v", err)
	}
	if _, err := svc.Request(ctx, "bukan-uuid", 1); !errors.Is(err,
		order.ErrOrderNotFound) {
		t.Errorf("ID rusak: %v", err)
	}
	for i, q := range places {
		for range 2 { // setiap pesan diantar dua kali
			err := repo.Serve(ctx, order.PlaceCommand{RequestID: q.ID},
				now)
			if err != nil {
				t.Fatal(err)
			}
		}
		got, err := svc.Request(ctx, q.ID, 1+i)
		want := "succeeded"
		if i >= 7 { // 7 x 4 = 28; dua kursi sisa tidak cukup
			want = "failed"
		}
		if err != nil || got.State != want ||
			(got.Problem == "sold-out") != (i >= 7) {
			t.Errorf("tempat %d: %+v, %v", i+1, got, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM orders`); n != 7 {
		t.Errorf("%d pesanan dibuat", n)
	}
}
