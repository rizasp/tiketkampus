package auth_test

import (
	"context"
	"crypto/sha256"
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
	ukm := auth.Attempt{Email: "ukm@musik.example",
		Password: "ukm-musik-rahasia-2027", IP: "192.0.2.10"}
	in, err := s.Login(ctx, ukm)
	tok, u := in.Token, in.User
	if err != nil || u.ID != 2 || u.Role != auth.Organizer {
		t.Fatalf("Login = %+v, %v", u, err)
	}
	if got, err := s.Authenticate(ctx, tok); err != nil || got != u {
		t.Errorf("Authenticate = %+v, %v", got, err)
	}
	// Perangkatnya dikenal, tetapi hanya untuk akun yang sama, dan
	// hanya selama 180 hari.
	repo := auth.NewPostgresRepository(pool)
	hash := sha256.Sum256([]byte(in.Device))
	for _, tc := range []struct {
		email string
		since time.Time
		want  bool
	}{
		{"ukm@musik.example", time.Now().Add(-time.Hour), true},
		{"rina@mhs.example", time.Now().Add(-time.Hour), false},
		{"ukm@musik.example", time.Now().Add(time.Hour), false},
	} {
		known, err := repo.KnownDevice(ctx, hash[:], tc.email, tc.since)
		if err != nil || known != tc.want {
			t.Errorf("KnownDevice %+v = %v, %v", tc, known, err)
		}
	}
	ukm.Device = in.Device
	if again, err := s.Login(ctx, ukm); err != nil || again.Device != "" {
		t.Errorf("login kedua: %+v, %v", again, err)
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
	_, err = s.Login(ctx, auth.Attempt{Email: "tamu@mhs.example"})
	if !errors.Is(err, auth.ErrInvalidCredentials) {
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
