package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/broker"
	"tiketkampus/internal/config"
	"tiketkampus/internal/eticket"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/order"
	"tiketkampus/internal/outbox"
	"tiketkampus/internal/push"
	"tiketkampus/internal/worker"
)

func runWorker(ctx context.Context, cfg config.Config,
	pool *pgxpool.Pool, log *slog.Logger) {
	w := &worker.Worker{DB: pool, AMQPURL: cfg.AMQPURL,
		Orders:  order.NewPostgresRepository(pool),
		Tickets: eticket.NewService(pool, cfg.Mail, cfg.BaseURL),
		Log:     log}
	if cfg.Push.PublicKey != "" {
		w.Push = push.NewService(pool, cfg.Push, cfg.BaseURL, time.Now)
	}
	if cfg.Assistant.Chat.BaseURL != "" {
		w.Search = newSearch(cfg, pool)
	}
	observe.Gauge("tiket_outbox_oldest_seconds",
		"Umur pesan tertua yang belum sampai ke broker.",
		func() float64 {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			_, oldest, err := outbox.Backlog(ctx, pool)
			if err != nil {
				return math.NaN() // tidak tahu berbeda dengan nol
			}
			return oldest
		})
	w.Run(ctx)
	log.Info("worker berhenti dengan bersih")
}

func newSearch(cfg config.Config, pool *pgxpool.Pool) *assistant.Store {
	embed := cfg.Assistant.Embed
	return &assistant.Store{DB: pool, Embed: embed.Embed,
		Embedder: embed.Model}
}

// newAssistant merakit asisten; ctx selesai saat server dimatikan.
func newAssistant(ctx context.Context, cfg config.Config,
	pool *pgxpool.Pool, log *slog.Logger) *assistant.Service {
	chat := cfg.Assistant.Chat
	return assistant.New(assistant.Service{
		Store: newSearch(cfg, pool), Model: &chat, Name: chat.Model,
		Price: cfg.Assistant.Price, Limits: cfg.Assistant.Limits,
		Closing: ctx, Now: time.Now, Log: log})
}

// deadLetters menjalankan "tiketkampus mati <antrean> [ulangi]".
func deadLetters(url string, args []string) error {
	if url == "" || len(args) == 0 {
		return errors.New("pemakaian: TIKET_AMQP_URL=... " +
			"tiketkampus mati <antrean> [ulangi]")
	}
	b, err := broker.Open(url)
	if err != nil {
		return err
	}
	defer b.Close()
	again := len(args) > 1 && args[1] == "ulangi"
	n := 0
	err = b.Dead(context.Background(), args[0],
		func(m broker.Message) bool {
			n++
			fmt.Println(m.ID, m.Key, string(m.Body))
			return again
		})
	if again {
		fmt.Printf("%d pesan diantar lagi\n", n)
	} else {
		fmt.Printf("%d pesan mati\n", n)
	}
	return err
}
