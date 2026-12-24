package order_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/order"
)

// Data awal dihitung dari hari ini: acara 1–3 belum dimulai,
// acara 4 sudah lewat.
var now = time.Now()

// Pengguna dari seed.sql: 1-2 penyelenggara, 3 admin, 4 Rina.
const rina = 4

func setup(t *testing.T) (*order.Service, *pgxpool.Pool) {
	pool := dbtest.New(t)
	if err := db.Seed(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	repo := order.NewPostgresRepository(pool)
	return order.NewService(repo, func() time.Time { return now }), pool
}

func TestPlace(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	in := order.PlaceInput{TicketTypeID: 4, Quantity: 2}
	o, err := svc.Place(ctx, rina, in, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.Total != 500000 || o.Status != "pending" || len(o.Tickets) != 0 ||
		!o.Deadline.CanExtend {
		t.Errorf("pesanan = %+v", o)
	}
	if o.Event.Title != "Konser Amal Himpunan" || o.TicketType != "VIP" {
		t.Errorf("acara = %+v, jenis = %q", o.Event, o.TicketType)
	}
	// Semua jalur baca menghasilkan pesanan yang sama persis.
	got, err := svc.Get(ctx, o.ID, rina)
	list, _, _ := svc.ByUser(ctx, rina, 0, 1)
	got.Deadline.ExpiresIn, list[0].Deadline.ExpiresIn = 0, 0
	if err != nil || fmt.Sprint(got) != fmt.Sprint(list[0]) ||
		got.Event.ID != o.Event.ID || got.TicketType != o.TicketType ||
		!got.Event.StartsAt.Equal(o.Event.StartsAt) {
		t.Errorf("Get = %+v, ByUser = %+v, err = %v", got, list, err)
	}
	types, _ := svc.TicketTypes(ctx, 2)
	if types[1].Name != "VIP" || types[1].Left != 48 {
		t.Errorf("jenis tiket acara 2 = %+v", types)
	}

	tests := []struct {
		in   order.PlaceInput
		want error
	}{
		{order.PlaceInput{TicketTypeID: 99}, order.ErrTicketTypeNotFound},
		{order.PlaceInput{TicketTypeID: 6}, order.ErrSalesClosed},
		{order.PlaceInput{TicketTypeID: 5, Quantity: 4}, nil},
	}
	for _, tc := range tests {
		if tc.in.Quantity == 0 {
			tc.in.Quantity = 1
		}
		if _, err := svc.Place(ctx, rina, tc.in, ""); !errors.Is(err,
			tc.want) {
			t.Errorf("Place(%+v): err = %v, seharusnya %v",
				tc.in, err, tc.want)
		}
	}
}

// TestWarTiket: 100 pembeli memesan satu tiket bersamaan dari jenis
// tiket berkuota 30. Tepat 30 pesanan boleh berhasil.
func TestWarTiket(t *testing.T) {
	svc, pool := setup(t)
	ctx := context.Background()
	// 100 pembeli terdaftar (ID 5-104), tanpa kata sandi: test ini
	// menguji pemesanan, bukan login.
	_, err := pool.Exec(ctx, `INSERT INTO users (email, name)
		SELECT 'pembeli' || i || '@mhs.example', 'Pembeli'
		FROM generate_series(1, 100) i`)
	if err != nil {
		t.Fatal(err)
	}
	var ok, soldOut atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 100 {
		wg.Go(func() {
			<-start
			_, err := svc.Place(ctx, 5+i, order.PlaceInput{
				TicketTypeID: 5, Quantity: 1}, "")
			switch {
			case err == nil:
				ok.Add(1)
			case errors.Is(err, order.ErrSoldOut):
				soldOut.Add(1)
			default:
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if ok.Load() != 30 || soldOut.Load() != 70 {
		t.Errorf("berhasil=%d habis=%d, seharusnya 30 dan 70",
			ok.Load(), soldOut.Load())
	}
	types, _ := svc.TicketTypes(ctx, 3)
	if types[0].Left != 0 {
		t.Errorf("sisa kuota = %d, seharusnya 0", types[0].Left)
	}
}

// TestCancel: pembatalan mengembalikan kuota tepat satu kali, dan
// hanya pemilik pesanan yang dapat membatalkannya.
func TestCancel(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	o, err := svc.Place(ctx, rina, order.PlaceInput{TicketTypeID: 4,
		Quantity: 3}, "")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		user int
		want error
	}{
		{1, order.ErrOrderNotFound}, // bukan pemilik
		{rina, nil},
		{rina, order.ErrNotCancellable}, // sudah dibatalkan
	}
	for _, tc := range tests {
		if err := svc.Cancel(ctx, o.ID, tc.user); !errors.Is(err,
			tc.want) {
			t.Errorf("Cancel oleh %d: err = %v, seharusnya %v",
				tc.user, err, tc.want)
		}
	}
	types, _ := svc.TicketTypes(ctx, 2)
	if types[1].Left != 50 {
		t.Errorf("sisa VIP = %d, seharusnya 50", types[1].Left)
	}
	mine, _, err := svc.ByUser(ctx, rina, 0, 10)
	if err != nil || len(mine) != 1 || mine[0].Status != "cancelled" ||
		len(mine[0].Tickets) != 0 || mine[0].Total != 750000 {
		t.Errorf("ByUser = %+v, %v", mine, err)
	}
	if got, err := svc.Get(ctx, o.ID, rina); err != nil ||
		got.Status != "cancelled" {
		t.Errorf("Get oleh pemilik = %+v, %v", got, err)
	}
	if _, err := svc.Get(ctx, o.ID, 1); !errors.Is(err,
		order.ErrOrderNotFound) {
		t.Errorf("Get oleh orang lain: err = %v", err)
	}
	if other, _, _ := svc.ByUser(ctx, 1, 0, 10); len(other) != 0 {
		t.Errorf("pesanan pengguna lain terlihat: %+v", other)
	}
}

// TestIdempotencyKey: request yang diulang dengan kunci yang sama,
// berurutan maupun bersamaan, hanya menghasilkan satu pesanan.
func TestIdempotencyKey(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	in := order.PlaceInput{TicketTypeID: 4, Quantity: 2}
	first, err := svc.Place(ctx, rina, in, "kunci-1")
	if err != nil || first.Replayed {
		t.Fatalf("pesanan pertama: %+v, %v", first, err)
	}
	again, err := svc.Place(ctx, rina, in, "kunci-1")
	if err != nil || !again.Replayed || again.ID != first.ID {
		t.Errorf("ulangan: %+v, %v", again, err)
	}
	in2 := order.PlaceInput{TicketTypeID: 4, Quantity: 1}
	if _, err := svc.Place(ctx, rina, in2, "kunci-1"); !errors.Is(err,
		order.ErrKeyReused) {
		t.Errorf("kunci sama, isi beda: err = %v", err)
	}
	// Kunci hanya unik per pengguna.
	if o, err := svc.Place(ctx, 1, in, "kunci-1"); err != nil ||
		o.Replayed {
		t.Errorf("pengguna lain dengan kunci sama: %+v, %v", o, err)
	}

	// Sepuluh request kembar bersamaan: satu pesanan, satu ID.
	ids := make(chan int, 10)
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			o, err := svc.Place(ctx, rina, in, "kunci-2")
			if err != nil {
				t.Error(err)
			}
			ids <- o.ID
		})
	}
	wg.Wait()
	close(ids)
	seen := map[int]bool{}
	for id := range ids {
		seen[id] = true
	}
	if len(seen) != 1 {
		t.Errorf("request kembar membuat %d pesanan", len(seen))
	}
	// VIP berkuota 50: tiga pesanan x 2 tiket = 6 terjual.
	types, _ := svc.TicketTypes(ctx, 2)
	if types[1].Left != 44 {
		t.Errorf("sisa VIP = %d, seharusnya 44", types[1].Left)
	}
}

func TestByUserPages(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	for _, id := range []int{3, 4, 3, 4, 3} {
		_, err := svc.Place(ctx, rina, order.PlaceInput{TicketTypeID: id,
			Quantity: 1}, "")
		if err != nil {
			t.Fatal(err)
		}
	}
	var got []int
	before := 0
	for range 10 {
		page, next, err := svc.ByUser(ctx, rina, before, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range page {
			got = append(got, o.ID)
		}
		if before = next; next == 0 {
			break
		}
	}
	if fmt.Sprint(got) != "[5 4 3 2 1]" {
		t.Errorf("pesanan lintas halaman = %v", got)
	}
}

// TestPersonLimit: empat pesanan bersamaan dari satu akun tetap hanya
// menghasilkan empat tiket sejenis; pesanan yang batal tidak dihitung.
func TestPersonLimit(t *testing.T) {
	svc, _ := setup(t)
	ctx := context.Background()
	in := order.PlaceInput{TicketTypeID: 4, Quantity: 2}
	var limited atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			_, err := svc.Place(ctx, rina, in, "")
			if errors.Is(err, order.ErrPersonLimit) {
				limited.Add(1)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if limited.Load() != 2 {
		t.Errorf("%d pesanan ditolak, seharusnya 2", limited.Load())
	}
	mine, _, _ := svc.ByUser(ctx, rina, 0, 10)
	if err := svc.Cancel(ctx, mine[0].ID, rina); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Place(ctx, rina, in, ""); err != nil {
		t.Errorf("sesudah membatalkan: %v", err)
	}
}

// TestTwinTakesLast: dua request kembar berebut tiket terakhir. Keduanya
// harus mendapat pesanan yang sama, bukan satu di antaranya "habis".
func TestTwinTakesLast(t *testing.T) {
	svc, pool := setup(t)
	ctx := context.Background()
	in := order.PlaceInput{TicketTypeID: 4, Quantity: 2}
	for i := range 10 {
		pool.Exec(ctx, `UPDATE ticket_types SET sold = quota - 2
			WHERE id = 4`)
		pool.Exec(ctx, "DELETE FROM orders")
		var ids [2]int
		var wg sync.WaitGroup
		for j := range ids {
			wg.Go(func() {
				o, err := svc.Place(ctx, rina, in, fmt.Sprint("k", i))
				if err != nil {
					t.Error(err)
				}
				ids[j] = o.ID
			})
		}
		wg.Wait()
		if ids[0] != ids[1] {
			t.Errorf("pesanan %v, seharusnya sama", ids)
		}
	}
}
