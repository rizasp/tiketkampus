package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
)

func TestAppRole(t *testing.T) {
	owner := dbtest.New(t)
	ctx := context.Background()
	const password = "kutip ' dan \\ boleh"
	for range 2 { // aman dijalankan setiap deploy
		if err := db.AppRole(ctx, owner, password); err != nil {
			t.Fatal(err)
		}
	}
	cfg := owner.Config()
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "tiket_app", password
	app, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	if _, err := db.Migrate(ctx, app); err != nil {
		t.Errorf("server tidak dapat menyala: %v", err)
	}
	if _, err := app.Exec(ctx, `INSERT INTO users (email, name)
		VALUES ('a@mhs.example', 'A')`); err != nil {
		t.Errorf("menulis baris: %v", err)
	}
	// Peran layanan lain di server PostgreSQL yang sama ditolak di pintu.
	if _, err := owner.Exec(ctx, `DO $$ BEGIN CREATE ROLE tetangga LOGIN
		PASSWORD 'x'; EXCEPTION WHEN duplicate_object THEN NULL;
		END $$`); err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.User, cfg.ConnConfig.Password = "tetangga", "x"
	other, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	var denied *pgconn.PgError
	if err := other.Ping(ctx); !errors.As(err, &denied) ||
		denied.Code != "42501" {
		t.Errorf("peran lain dapat masuk: %v", err)
	}
	for _, sql := range []string{
		"DROP TABLE orders",
		"ALTER TABLE users ADD COLUMN x text",
		"CREATE TABLE x (y text)",
		"COPY users TO PROGRAM 'cat > /tmp/users'",
		"SELECT pg_read_file('/etc/passwd')",
		"UPDATE goose_db_version SET version_id = 1",
	} {
		_, err := app.Exec(ctx, sql)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: %v, seharusnya ditolak", sql, err)
		}
	}
}
