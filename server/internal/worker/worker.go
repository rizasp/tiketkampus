// Package worker menjalankan pekerjaan aplikasi utama yang tidak
// ditunggu pengguna. Email dan push dikerjakan layanan notifikasi.
package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/broker"
	"tiketkampus/internal/event"
	"tiketkampus/internal/jobs"
	"tiketkampus/internal/order"
	"tiketkampus/internal/privacy"
	"tiketkampus/internal/push"
)

type Worker struct {
	DB      *pgxpool.Pool
	AMQPURL string
	Orders  *order.PostgresRepository
	Push    *push.Service    // nil = pengingat dimatikan
	Search  *assistant.Store // nil = asisten dimatikan
	Log     *slog.Logger
}

func (w *Worker) consumers() []jobs.Consumer {
	return []jobs.Consumer{
		// Dari layanan pembayaran: uang sudah masuk, terima atau tolak?
		{Queue: broker.Queue{Name: "pembayaran",
			Keys: []string{"payment.received"}, Retries: 20,
			Delay: 5 * time.Second}, Workers: 4,
			Handle: jobs.Handler(func(ctx context.Context,
				p order.Payment) error {
				_, err := w.Orders.Pay(ctx, p)
				return err
			})},
		// Satu per satu menurut urutan datang, juga bila worker-nya
		// ada beberapa.
		{Queue: broker.Queue{Name: "pesanan",
			Keys: []string{"order.place"}, Retries: 50,
			Delay: time.Second, Single: true}, Workers: 1,
			Handle: jobs.Handler(func(ctx context.Context,
				c order.PlaceCommand) error {
				return w.Orders.Serve(ctx, c, time.Now())
			})},
		// Dari layanan notifikasi: browser ini sudah mencabut izinnya.
		{Queue: broker.Queue{Name: "langganan",
			Keys: []string{"subscription.gone"}, Retries: 5,
			Delay: time.Minute}, Workers: 1,
			Handle: jobs.Handler(func(ctx context.Context,
				g push.Gone) error {
				return push.Forget(ctx, w.DB, g)
			})},
		{Queue: broker.Queue{Name: "indeks",
			Keys: []string{"event.changed"}, Retries: 8,
			Delay: 30 * time.Second}, Workers: 1,
			Handle: jobs.Handler(func(ctx context.Context,
				c event.Changed) error {
				if w.Search == nil {
					return nil
				}
				return w.Search.Index(ctx, c.EventID)
			})},
	}
}

// Run bekerja sampai ctx selesai. Pekerjaan berkala tidak bergantung
// pada broker: kursi tetap dilepas selama RabbitMQ mati.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	every := func(d time.Duration, what string,
		do func(context.Context) (int, error)) {
		wg.Go(func() { jobs.Every(ctx, d, w.Log, what, do) })
	}
	every(15*time.Second, "pesanan kedaluwarsa",
		func(ctx context.Context) (int, error) {
			return w.Orders.Expire(ctx, 500)
		})
	// Tidak bergantung pada fitur mana yang menyala: data dari fitur yang
	// sudah dimatikan pun harus pergi pada waktunya.
	every(time.Hour, "masa simpan habis",
		(&privacy.Service{DB: w.DB}).Expire)
	if w.Push != nil {
		every(time.Minute, "pengingat dicatat", w.Push.Remind)
	}
	jobs.Runner{DB: w.DB, AMQPURL: w.AMQPURL, Log: w.Log,
		Consumers: w.consumers()}.Run(ctx)
}
