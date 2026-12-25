// Package dbtest menyediakan basis data sekali pakai untuk pengujian.
package dbtest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/db"
	"tiketkampus/internal/testenv"
)

// New membuat basis data aplikasi utama dengan skema lengkap. Setiap
// test mendapat miliknya sendiri, jadi semuanya boleh bersamaan.
func New(t testing.TB) *pgxpool.Pool { return create(t, template) }

// NewFrom melakukan hal yang sama untuk layanan kecil.
func NewFrom(t testing.TB, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	pool := create(t, func(context.Context, *pgx.Conn, string) (string,
		error) {
		return "template1", nil
	})
	_, err := db.MigrateFrom(t.Context(), pool, migrations)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

// create menyalin satu basis data ke nama acak dan menghapus salinannya
// setelah test selesai.
func create(t testing.TB, from func(context.Context, *pgx.Conn, string) (
	string, error)) *pgxpool.Pool {
	t.Helper()
	url := testenv.Start(t, testenv.Postgres)
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("tiket_test_%d", rand.Uint32())
	// Cleanup berjalan dengan urutan terbalik: pool ditutup dulu, lalu
	// basis data dihapus. DROP yang gagal dilaporkan agar basis data
	// sisa tidak luput dari perhatian.
	t.Cleanup(func() {
		_, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+name+
			" WITH (FORCE)")
		if err != nil {
			t.Errorf("gagal menghapus basis data test %s: %v", name, err)
		}
		admin.Close(ctx)
	})
	tpl, err := from(ctx, admin, url)
	if err != nil {
		t.Fatal(err)
	}
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE "+tpl)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := connect(ctx, url, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// template menjalankan migrasi satu kali ke basis data induk; New cukup
// menyalinnya. Namanya memuat sidik jari berkas migrasi, jadi migrasi
// yang berubah mendapat induk baru. Kuncinya mencegah dua proses test
// membuat induk yang sama bersamaan.
func template(ctx context.Context, admin *pgx.Conn, url string) (string,
	error) {
	name := "tiket_induk_" + db.Fingerprint()
	const lock = 17
	if _, err := admin.Exec(ctx, "SELECT pg_advisory_lock($1)",
		lock); err != nil {
		return "", err
	}
	defer admin.Exec(ctx, "SELECT pg_advisory_unlock($1)", lock)
	_, err := admin.Exec(ctx, "CREATE DATABASE "+name)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P04" {
		return name, nil // sudah dibuat test lain
	} else if err != nil {
		return "", err
	}
	pool, err := connect(ctx, url, name)
	if err == nil {
		_, err = db.Migrate(ctx, pool)
		pool.Close() // induk tidak boleh punya koneksi saat disalin
	}
	if err != nil { // jangan tinggalkan induk yang setengah jadi
		admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
	}
	return name, err
}

func connect(ctx context.Context, url, name string) (*pgxpool.Pool,
	error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.ConnConfig.Database = name
	return pgxpool.NewWithConfig(ctx, cfg)
}
