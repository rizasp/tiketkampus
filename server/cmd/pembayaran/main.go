// pembayaran adalah satu-satunya layanan yang mengenal gerbang
// pembayaran: rahasianya, bentuk webhook-nya, dan cara mengembalikan
// uang. Aplikasi utama hanya tahu "uang masuk" dan menjawab "diterima"
// atau "ditolak".
//
// Paketnya bernama main, jadi tidak satu pun isinya dapat diimpor
// layanan lain. Itu disengaja (Subbab 24.4).
//
//	pembayaran          bekerja sampai dihentikan
//	pembayaran sehat    bertanya kepada yang sedang berjalan
package main

import (
	"cmp"
	"context"
	"embed"
	"errors"
	"log/slog"
	"os"
	"sync"
	"time"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/jobs"
	"tiketkampus/internal/payment"
	"tiketkampus/internal/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("pembayaran berhenti dengan kesalahan", "err", err)
		os.Exit(1)
	}
}

func run() error {
	env := &service.Env{Prefix: "BAYAR_"}
	// Dua pintu: yang pertama untuk gerbang pembayaran di internet, yang
	// kedua untuk aplikasi utama. Proxy hanya meneruskan yang pertama.
	public := cmp.Or(env.Get("ADDR"), ":8091")
	partners := cmp.Or(env.Get("PARTNER_ADDR"), ":8092")
	if len(os.Args) > 1 && os.Args[1] == "sehat" {
		return service.Healthy(public)
	}
	gate := payment.Config{URL: env.Must("GATE_URL"),
		Secret: env.Secret("GATE_SECRET")}
	amqp, token := env.Must("AMQP_URL"), env.Secret("TOKEN")
	return service.Run("pembayaran", env, migrations, func(
		ctx context.Context, b service.Base) error {
		s := &store{b.DB}
		if err := errors.Join(
			service.Listen(ctx, public, webhook(gate, s, b.Log), b.Log),
			service.Listen(ctx, partners, charges(gate, token), b.Log),
		); err != nil {
			return err
		}
		b.Log.Info("pintu dibuka", "umum", public, "mitra", partners)
		s.watch(ctx)
		var wg sync.WaitGroup
		defer wg.Wait()
		wg.Go(func() {
			jobs.Every(ctx, time.Minute, b.Log, "ditanyakan lagi",
				s.AskAgain)
		})
		jobs.Runner{DB: b.DB, AMQPURL: amqp, Log: b.Log,
			Consumers: consumers(gate, s)}.Run(ctx)
		return nil
	})
}

func consumers(gate payment.Config, s *store) []jobs.Consumer {
	return []jobs.Consumer{
		{Queue: broker.Queue{Name: "putusan",
			Keys: []string{"payment.decided"}, Retries: 20,
			Delay: 5 * time.Second}, Workers: 4,
			Handle: jobs.Handler(s.Decide)},
		{Queue: broker.Queue{Name: "pengembalian",
			Keys: []string{"refund.due"}, Retries: 20,
			Delay: time.Minute}, Workers: 1,
			Handle: jobs.Handler(func(ctx context.Context,
				d refundDue) error {
				return s.Refund(ctx, d, gate.Refund)
			})},
	}
}
