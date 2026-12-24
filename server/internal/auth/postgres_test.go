package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
)

func TestPostgresRepository(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := auth.NewService(auth.NewPostgresRepository(pool), time.Now)

	// Pengguna dari seed.sql dapat masuk dengan kata sandinya.
	tok, u, err := s.Login(ctx, "ukm@musik.example",
		"ukm-musik-rahasia-2027", "192.0.2.10")
	if err != nil || u.ID != 2 || u.Role != auth.Organizer {
		t.Fatalf("Login = %+v, %v", u, err)
	}
	if got, err := s.Authenticate(ctx, tok); err != nil || got != u {
		t.Errorf("Authenticate = %+v, %v", got, err)
	}
	// Peran dibaca dari tabel users pada setiap request, jadi
	// pencabutan peran berlaku seketika tanpa menunggu login ulang.
	pool.Exec(ctx, `UPDATE users SET role = 'attendee' WHERE id = 2`)
	if got, _ := s.Authenticate(ctx, tok); got.Role != auth.Attendee {
		t.Errorf("setelah peran dicabut: %v", got.Role)
	}
	// Hanya hash token yang tersimpan, bukan token itu sendiri.
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM sessions
		WHERE token_hash = $1::text::bytea`, tok).Scan(&n)
	if n != 0 {
		t.Error("token disimpan apa adanya")
	}

	_, err = s.Register(ctx, auth.RegisterInput{Email: "rina@mhs.example",
		Name: "Rina", Password: "kata sandi baru yang panjang"})
	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Errorf("email ganda: err = %v", err)
	}
	// Pembeli tamu Bab 8 (password_hash NULL) tidak dapat masuk.
	pool.Exec(ctx, `INSERT INTO users (email, name)
		VALUES ('tamu@mhs.example', 'Tamu')`)
	if _, _, err := s.Login(ctx, "tamu@mhs.example",
		"", "192.0.2.10"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("pengguna tamu: err = %v", err)
	}

	if err := s.Logout(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, tok); !errors.Is(err,
		auth.ErrNoSession) {
		t.Errorf("setelah logout: err = %v", err)
	}
}
