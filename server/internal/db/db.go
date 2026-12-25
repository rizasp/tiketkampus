// Package db membuka pool koneksi PostgreSQL dan mengelola skema.
package db

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

//go:embed migrations/*.sql
var migrations embed.FS

//go:embed seed.sql
var seedSQL string

// Open membuat pool koneksi dan memastikan basis data dapat dihubungi.
// Ukuran pool diatur lewat URL, mis. "...?pool_max_conns=20".
func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("TIKET_DATABASE_URL: %w", err)
	}
	cfg.MaxConnLifetime = 30 * time.Minute
	// Setiap query menjadi span bila request-nya sedang direkam. Yang
	// ikut hanya teks SQL-nya; nilai parameternya data orang.
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(
		otelpgx.WithDisableConnectionDetailsInAttributes())
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	pctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("menghubungi basis data: %w", err)
	}
	return pool, nil
}

// Migrate menjalankan semua migrasi yang belum diterapkan. Berkas
// migrasi disematkan ke biner, sehingga versi kode dan skema selalu
// berpasangan. Advisory lock PostgreSQL memastikan hanya satu salinan
// server yang bermigrasi bila beberapa salinan dinyalakan bersamaan.
func Migrate(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	return MigrateFrom(ctx, pool, migrations)
}

// MigrateFrom memakai folder migrations/ milik layanan lain. Setiap
// layanan mempunyai basis data dan riwayat skemanya sendiri.
func MigrateFrom(ctx context.Context, pool *pgxpool.Pool,
	files fs.FS) ([]string, error) {
	dir, err := fs.Sub(files, "migrations")
	if err != nil {
		return nil, err
	}
	sqlDB := stdlib.OpenDBFromPool(pool) // goose memakai database/sql
	defer sqlDB.Close()                  // pool tidak ikut ditutup
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, dir,
		goose.WithSessionLocker(locker))
	if err != nil {
		return nil, err
	}
	results, err := p.Up(ctx)
	var applied []string
	for _, r := range results {
		applied = append(applied, r.Source.Path)
	}
	return applied, err
}

// Fingerprint adalah sidik jari semua berkas migrasi.
func Fingerprint() string {
	h := sha256.New()
	files, _ := fs.Glob(migrations, "migrations/*.sql")
	for _, f := range files {
		body, _ := migrations.ReadFile(f)
		h.Write(body)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:6])
}

// Seed mengganti seluruh isi basis data dengan data contoh.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, seedSQL)
	return err
}
