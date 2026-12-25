// Package jobs menjalankan antrean milik satu layanan: mengantar outbox
// miliknya, menerima pesan, dan menyambung lagi bila broker terputus.
// Isinya urusan teknis saja, jadi boleh dipakai semua layanan.
package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/outbox"
)

// Consumer adalah satu antrean dan yang mengerjakannya.
type Consumer struct {
	broker.Queue
	Workers int
	Handle  func(context.Context, broker.Message) error
}

type Runner struct {
	DB        *pgxpool.Pool // tempat outbox layanan ini
	AMQPURL   string
	Log       *slog.Logger
	Consumers []Consumer
}

// Handler membuka isi pesan dan membatasi lamanya satu pekerjaan. Field
// yang tidak dikenal dilewati: pengirimnya boleh lebih baru dari kita.
func Handler[T any](do func(context.Context, T) error) func(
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

// Run bekerja sampai ctx selesai.
func (r Runner) Run(ctx context.Context) {
	for ctx.Err() == nil {
		err := r.session(ctx)
		if ctx.Err() != nil {
			return
		}
		r.Log.Error("broker tidak terhubung; mencoba lagi", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

// session memakai satu koneksi broker sampai koneksi itu putus. Satu
// bagian yang berhenti menghentikan bagian lainnya.
func (r Runner) session(ctx context.Context) error {
	b, err := broker.Open(r.AMQPURL)
	if err != nil {
		return err
	}
	defer b.Close()
	for _, c := range r.Consumers {
		if err := b.Declare(c.Queue); err != nil {
			return err
		}
	}
	r.Log.Info("worker siap")
	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error { return outbox.Run(ctx, r.DB, b.Publish) })
	for _, c := range r.Consumers {
		g.Go(func() error {
			return b.Consume(ctx, c.Name, c.Workers, r.logged(c))
		})
	}
	return g.Wait()
}

func (r Runner) logged(c Consumer) func(context.Context,
	broker.Message) error {
	return func(ctx context.Context, m broker.Message) error {
		start := time.Now()
		// Trace-nya dilanjutkan dari request yang melahirkan pesan ini.
		ctx, span := observe.Start(observe.Resume(ctx, m.Trace),
			"antrean "+c.Name, trace.WithSpanKind(trace.SpanKindConsumer))
		err := c.Handle(ctx, m)
		observe.End(span, err)
		lasted, result := time.Since(start), "selesai"
		log := r.Log.With("antrean", c.Name, "pesan", m.ID,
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

// Every mengerjakan do sekarang, lalu setiap d, sampai ctx selesai.
func Every(ctx context.Context, d time.Duration, log *slog.Logger,
	what string, do func(context.Context) (int, error)) {
	tick := time.NewTicker(d)
	defer tick.Stop()
	for {
		if n, err := do(ctx); err != nil && ctx.Err() == nil {
			log.Error(what, "err", err)
		} else if n > 0 {
			log.Info(what, "jumlah", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
