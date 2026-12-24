// Package worker menjalankan pekerjaan yang tidak ditunggu pengguna.
package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/broker"
	"tiketkampus/internal/eticket"
	"tiketkampus/internal/event"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/order"
	"tiketkampus/internal/outbox"
	"tiketkampus/internal/privacy"
	"tiketkampus/internal/push"
)

type Worker struct {
	DB      *pgxpool.Pool
	AMQPURL string
	Orders  *order.PostgresRepository
	Tickets *eticket.Service
	Push    *push.Service    // nil = pengingat dimatikan
	Search  *assistant.Store // nil = asisten dimatikan
	Log     *slog.Logger
}

type consumer struct {
	broker.Queue
	workers int
	handle  func(context.Context, broker.Message) error
}

func (w *Worker) consumers() []consumer {
	return []consumer{
		{broker.Queue{Name: "etiket", Keys: []string{"order.paid"},
			Retries: 8, Delay: 30 * time.Second}, 4,
			handler(func(ctx context.Context, p order.Paid) error {
				return w.Tickets.Deliver(ctx, p.OrderID)
			})},
		// Satu per satu menurut urutan datang, juga bila worker-nya
		// ada beberapa.
		{broker.Queue{Name: "pesanan", Keys: []string{"order.place"},
			Retries: 50, Delay: time.Second, Single: true}, 1,
			handler(func(ctx context.Context, c order.PlaceCommand) error {
				return w.Orders.Serve(ctx, c, time.Now())
			})},
		{broker.Queue{Name: "pengingat", Keys: []string{"reminder.due"},
			Retries: 5, Delay: time.Minute}, 4,
			handler(func(ctx context.Context, d push.Due) error {
				if w.Push == nil {
					return nil
				}
				return w.Push.Send(ctx, d)
			})},
		{broker.Queue{Name: "indeks", Keys: []string{"event.changed"},
			Retries: 8, Delay: 30 * time.Second}, 1,
			handler(func(ctx context.Context, c event.Changed) error {
				if w.Search == nil {
					return nil
				}
				return w.Search.Index(ctx, c.EventID)
			})},
	}
}

// handler membuka isi pesan dan membatasi lamanya satu pekerjaan.
func handler[T any](do func(context.Context, T) error) func(
	context.Context, broker.Message) error {
	return func(ctx context.Context, m broker.Message) error {
		var data T
		if err := json.Unmarshal(m.Body, &data); err != nil {
			return fmt.Errorf("%w: %w", broker.ErrPermanent, err)
		}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		return do(ctx, data)
	}
}

// Run bekerja sampai ctx selesai. Pekerjaan berkala tidak bergantung
// pada broker: kursi tetap dilepas selama RabbitMQ mati.
func (w *Worker) Run(ctx context.Context) {
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() {
		w.every(ctx, 15*time.Second, "pesanan kedaluwarsa",
			func(ctx context.Context) (int, error) {
				return w.Orders.Expire(ctx, 500)
			})
	})
	// Tidak bergantung pada fitur mana yang menyala: data dari fitur yang
	// sudah dimatikan pun harus pergi pada waktunya.
	wg.Go(func() {
		w.every(ctx, time.Hour, "masa simpan habis",
			(&privacy.Service{DB: w.DB}).Expire)
	})
	if w.Push != nil {
		wg.Go(func() {
			w.every(ctx, time.Minute, "pengingat dicatat", w.Push.Remind)
		})
	}
	for ctx.Err() == nil {
		err := w.session(ctx)
		if ctx.Err() != nil {
			return
		}
		w.Log.Error("broker tidak terhubung; mencoba lagi", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

func (w *Worker) every(ctx context.Context, d time.Duration, what string,
	do func(context.Context) (int, error)) {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		if n, err := do(ctx); err != nil && ctx.Err() == nil {
			w.Log.Error(what, "err", err)
		} else if n > 0 {
			w.Log.Info(what, "jumlah", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// session memakai satu koneksi broker sampai koneksi itu putus. Satu
// bagian yang berhenti menghentikan bagian lainnya.
func (w *Worker) session(ctx context.Context) error {
	b, err := broker.Open(w.AMQPURL)
	if err != nil {
		return err
	}
	defer b.Close()
	consumers := w.consumers()
	for _, c := range consumers {
		if err := b.Declare(c.Queue); err != nil {
			return err
		}
	}
	w.Log.Info("worker siap")
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return outbox.Run(ctx, w.DB, b.Publish) })
	for _, c := range consumers {
		g.Go(func() error {
			return b.Consume(ctx, c.Name, c.workers, w.logged(c))
		})
	}
	return g.Wait()
}

func (w *Worker) logged(c consumer) func(context.Context,
	broker.Message) error {
	return func(ctx context.Context, m broker.Message) error {
		start := time.Now()
		// Trace-nya dilanjutkan dari request yang melahirkan pesan ini.
		ctx, span := observe.Start(observe.Resume(ctx, m.Trace),
			"antrean "+c.Name, trace.WithSpanKind(trace.SpanKindConsumer))
		err := c.handle(ctx, m)
		observe.End(span, err)
		lasted, result := time.Since(start), "selesai"
		log := w.Log.With("antrean", c.Name, "pesan", m.ID,
			"percobaan", m.Tries+1, "lama", lasted)
		if err != nil {
			result = "gagal"
			log.WarnContext(ctx, "pekerjaan gagal", "err", err)
		} else {
			log.InfoContext(ctx, "pekerjaan selesai")
		}
		observe.Jobs.WithLabelValues(c.Name, result).
			Observe(lasted.Seconds())
		return err
	}
}
