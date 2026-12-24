package worker

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/eticket"
	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/testenv"
)

// mailbox adalah server surat kecil yang menghitung email diterima.
func mailbox(t *testing.T) (addr string, received *atomic.Int64) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	received = new(atomic.Int64)
	serve := func(c net.Conn) {
		defer c.Close()
		fmt.Fprint(c, "220 siap\r\n")
		body := false
		for r := bufio.NewScanner(c); r.Scan(); {
			switch line := r.Text(); {
			case body && line == ".":
				body = false
				received.Add(1)
				fmt.Fprint(c, "250 diterima\r\n")
			case body:
			case strings.HasPrefix(line, "DATA"):
				body = true
				fmt.Fprint(c, "354 silakan\r\n")
			default:
				fmt.Fprint(c, "250 ok\r\n")
			}
		}
	}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go serve(c)
		}
	}()
	return l.Addr().String(), received
}

// TestPipeline menjalankan alurnya dari ujung ke ujung: antrean
// penjualan, pembayaran, outbox, broker, lalu email.
func TestPipeline(t *testing.T) {
	url := testenv.Start(t, testenv.RabbitMQ)
	pool := dbtest.New(t)
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	addr, received := mailbox(t)
	repo := order.NewPostgresRepository(pool)
	w := &Worker{DB: pool, AMQPURL: url, Orders: repo,
		Tickets: eticket.NewService(pool, eticket.Mailer{Addr: addr,
			From: "tiket@kampus.example"}, "https://tiket.example"),
		Search: &assistant.Store{DB: pool, Embedder: "tiruan",
			Embed: func(_ context.Context, texts ...string) ([][]float32,
				error) {
				out := make([][]float32, len(texts))
				for i := range out {
					out[i] = make([]float32, 768)
					out[i][i] = 1
				}
				return out, nil
			}},
		Log: slog.New(slog.DiscardHandler)}
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()

	svc := order.NewService(repo, time.Now)
	q, err := svc.Enqueue(ctx, 4, order.PlaceInput{TicketTypeID: 4,
		Quantity: 2}, "kunci")
	if err != nil {
		t.Fatal(err)
	}
	for q.State == "queued" && err == nil {
		time.Sleep(50 * time.Millisecond)
		q, err = svc.Request(ctx, q.ID, 4)
	}
	if err != nil || q.State != "succeeded" || q.OrderID == 0 {
		t.Fatalf("antrean: %+v, %v", q, err)
	}
	for range 2 { // kabar pembayaran yang sama tiba dua kali
		refund, err := repo.Pay(ctx, order.Payment{ID: "pay_1",
			OrderID: q.OrderID, Amount: 500000})
		if refund || err != nil {
			t.Fatalf("bayar: %v, %v", refund, err)
		}
	}
	for received.Load() == 0 && ctx.Err() == nil {
		time.Sleep(50 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond) // beri waktu bagi email kedua
	if received.Load() != 1 {
		t.Errorf("%d email terkirim", received.Load())
	}
	// Acara yang diubah penyelenggara masuk indeks asisten.
	_, err = event.NewPostgresRepository(pool).SetInfo(ctx, 2, 1,
		[]event.Info{{Question: "Ada musala?", Answer: "Sisi timur"}})
	if err != nil {
		t.Fatal(err)
	}
	for n := 0; n == 0; time.Sleep(50 * time.Millisecond) {
		err := pool.QueryRow(ctx, `SELECT count(*) FROM event_passages
			WHERE title = 'Ada musala?'`).Scan(&n)
		if err != nil {
			t.Fatal(err) // termasuk bila waktunya habis
		}
	}
	stop()
	<-done // berhenti dengan bersih
}

// TestExpireWithoutAssistant: pemasangan yang mematikan asisten tetap
// menghapus percakapan lama.
func TestExpireWithoutAssistant(t *testing.T) {
	pool := dbtest.New(t)
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err := pool.Exec(ctx, `INSERT INTO assistant_answers
		(conversation_id, user_id, question, model, prompt, cost, created_at)
		SELECT gen_random_uuid(), 4, 'q', 'm', 1, 0, now() - age
		FROM unnest(ARRAY[interval '29 days', interval '31 days']) age`)
	if err != nil {
		t.Fatal(err)
	}
	w := &Worker{DB: pool, Orders: order.NewPostgresRepository(pool),
		Log: slog.New(slog.DiscardHandler)}
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	left := 2
	for left == 2 && err == nil {
		time.Sleep(20 * time.Millisecond)
		err = pool.QueryRow(ctx, `SELECT count(*)
			FROM assistant_answers`).Scan(&left)
	}
	stop()
	<-done
	if left != 1 || err != nil {
		t.Errorf("%d percakapan tersisa, bukan 1: %v", left, err)
	}
}
