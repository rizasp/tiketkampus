package worker

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/broker"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/testenv"
)

// TestPipeline menjalankan alur aplikasi utama dari ujung ke ujung:
// antrean penjualan, pembayaran, outbox, lalu kabar untuk layanan lain.
func TestPipeline(t *testing.T) {
	url := testenv.Start(t, testenv.RabbitMQ)
	pool := dbtest.New(t)
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// Test ini berperan sebagai dua layanan lain.
	b, err := broker.Open(url)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	got := make(chan string, 10)
	for name, key := range map[string]string{"putusan": "payment.decided",
		"etiket": "order.paid"} {
		q := broker.Queue{Name: name, Keys: []string{key}, Retries: 1,
			Delay: time.Second}
		if err := b.Declare(q); err != nil {
			t.Fatal(err)
		}
		go b.Consume(ctx, name, 1, func(_ context.Context,
			m broker.Message) error {
			got <- m.Key + " " + string(m.Body)
			return nil
		})
	}
	repo := order.NewPostgresRepository(pool)
	w := &Worker{DB: pool, AMQPURL: url, Orders: repo,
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
	news := fmt.Sprintf(`{"payment_id":"pay_1","order_id":%d,`+
		`"amount":500000}`, q.OrderID)
	for i := range 2 { // kabar pembayaran yang sama tiba dua kali
		err := b.Publish(ctx, broker.Message{ID: fmt.Sprint("m", i),
			Key: "payment.received", Body: []byte(news)})
		if err != nil {
			t.Fatal(err)
		}
	}
	count := map[string]int{}
	for range 3 { // dua jawaban yang sama, dan satu e-tiket
		select {
		case m := <-got:
			count[m]++
		case <-ctx.Done():
			t.Fatalf("hanya menerima %v", count)
		}
	}
	yes := fmt.Sprintf(`payment.decided {"accepted": true, "order_id": %d`+
		`, "payment_id": "pay_1"}`, q.OrderID)
	if count[yes] != 2 || len(count) != 2 || len(got) != 0 {
		t.Errorf("pesan yang keluar: %v", count)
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
