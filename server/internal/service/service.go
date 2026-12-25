// Package service memuat yang sama di setiap layanan kecil: konfigurasi
// dari lingkungan, log, trace, metrik, basis data sendiri, dan berhenti
// dengan bersih. Aturan bisnis tidak pernah masuk ke sini.
package service

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/db"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/outbox"
)

// Env membaca variabel lingkungan dengan satu awalan, mis. "BAYAR_".
type Env struct {
	Prefix  string
	missing []string
}

func (e *Env) Get(name string) string { return os.Getenv(e.Prefix + name) }

// Must mencatat yang kosong; Err melaporkan semuanya sekaligus.
func (e *Env) Must(name string) string {
	v := e.Get(name)
	if v == "" {
		e.missing = append(e.missing, e.Prefix+name)
	}
	return v
}

// Secret juga menolak rahasia yang terlalu pendek untuk dipercaya.
func (e *Env) Secret(name string) string {
	v := e.Must(name)
	if v != "" && len(v) < 24 {
		e.missing = append(e.missing, e.Prefix+name+" (24 karakter)")
	}
	return v
}

func (e *Env) Err() error {
	if len(e.missing) > 0 {
		return fmt.Errorf("wajib diisi: %v", e.missing)
	}
	return nil
}

// Base adalah yang diterima setiap layanan saat dinyalakan.
type Base struct {
	Log *slog.Logger
	DB  *pgxpool.Pool
}

// Run menyiapkan semuanya, menjalankan main sampai SIGTERM, lalu
// membereskannya. Nama layanan muncul di trace dan di log.
func Run(name string, env *Env, migrations fs.FS,
	main func(context.Context, Base) error) error {
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := observe.NewLog(env.Get("ENV") == "production").
		With("layanan", name)
	database := env.Must("DATABASE_URL")
	if err := env.Err(); err != nil {
		return err
	}
	ratio, err := strconv.ParseFloat(cmp.Or(env.Get("TRACE_RATIO"),
		"0.05"), 64)
	if err != nil {
		return err
	}
	flush, err := observe.Tracing(ctx, name, "", env.Get("TRACE_URL"),
		ratio)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(),
			3*time.Second)
		defer cancel()
		_ = flush(ctx)
	}()
	pool, err := db.Open(ctx, database)
	if err != nil {
		return err
	}
	defer pool.Close()
	applied, err := db.MigrateFrom(ctx, pool, migrations)
	if err != nil {
		return err
	}
	log.Info("layanan berjalan", "migrasi", applied)
	if addr := env.Get("METRICS_ADDR"); addr != "" {
		observe.Pool(pool)
		outbox.Watch(ctx, pool)
		if err := observe.Serve(ctx, addr, log); err != nil {
			return err
		}
	}
	err = main(ctx, Base{Log: log, DB: pool})
	log.Info("layanan berhenti")
	return err
}
