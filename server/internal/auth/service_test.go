package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

// clock adalah jam palsu yang dapat dimajukan oleh test.
type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock               { return &clock{time.Unix(1.8e9, 0)} }
func ctx() context.Context           { return context.Background() }

const ip = "192.0.2.10" // alamat dokumentasi RFC 5737

func TestRegisterValidation(t *testing.T) {
	s := NewService(NewMemoryRepository(), time.Now)
	_, err := s.Register(ctx(), RegisterInput{Email: "bukan email",
		Name: "", Password: "pendek"})
	var verr ValidationError
	if !errors.As(err, &verr) || len(verr) != 3 {
		t.Fatalf("err = %v", err)
	}
	_, err = s.Register(ctx(), RegisterInput{Email: "rina@mhs.example",
		Name: "Rina", Password: "rina-rina-rina-rina"})
	if !errors.As(err, &verr) || verr["password"] == "" {
		t.Errorf("kata sandi berisi nama email diterima: %v", err)
	}
	u, err := s.Register(ctx(), RegisterInput{Email: " Rina@Mhs.example",
		Name: "Rina", Password: "kuda baterai staples benar"})
	if err != nil || u.Role != Attendee || u.Email != "rina@mhs.example" {
		t.Fatalf("Register = %+v, %v", u, err)
	}
	_, err = s.Register(ctx(), RegisterInput{Email: "rina@mhs.example",
		Name: "Rina 2", Password: "kuda baterai staples benar"})
	if !errors.Is(err, ErrEmailTaken) {
		t.Errorf("email ganda: err = %v", err)
	}
}

func TestLoginAndSessionTimeouts(t *testing.T) {
	c := newClock()
	repo := NewMemoryRepository()
	repo.AddUser("rina@mhs.example", "Rina", Attendee,
		"kuda baterai staples benar")
	s := NewService(repo, c.now)

	if _, _, err := s.Login(ctx(), "rina@mhs.example",
		"salah", ip); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("kata sandi salah: err = %v", err)
	}
	if _, _, err := s.Login(ctx(), "tidak@ada.example",
		"apa saja", ip); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("email tak ada: err = %v", err)
	}
	tok, u, err := s.Login(ctx(), "RINA@mhs.example",
		"kuda baterai staples benar", ip)
	if err != nil || u.ID != 1 || len(tok) != 26 {
		t.Fatalf("Login = %q %+v %v", tok, u, err)
	}

	// Dipakai setiap 20 jam: idle timeout (24 jam) tidak tercapai,
	// tetapi absolute timeout (7 hari) tetap mengakhiri sesi.
	start := c.t
	for c.t.Sub(start) < AbsoluteTimeout {
		if _, err := s.Authenticate(ctx(), tok); err != nil {
			t.Fatalf("jam ke-%v: %v", c.t.Sub(start).Hours(), err)
		}
		c.add(20 * time.Hour)
	}
	if _, err := s.Authenticate(ctx(), tok); !errors.Is(err,
		ErrNoSession) {
		t.Errorf("setelah 7 hari: err = %v", err)
	}

	// Sesi baru yang dibiarkan 25 jam berakhir karena idle timeout.
	tok, _, _ = s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", ip)
	c.add(25 * time.Hour)
	if _, err := s.Authenticate(ctx(), tok); !errors.Is(err,
		ErrNoSession) {
		t.Errorf("sesi idle: err = %v", err)
	}

	tok, _, _ = s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", ip)
	s.Logout(ctx(), tok)
	if _, err := s.Authenticate(ctx(), tok); !errors.Is(err,
		ErrNoSession) {
		t.Errorf("setelah logout: err = %v", err)
	}
}

func TestLoginRateLimit(t *testing.T) {
	c := newClock()
	repo := NewMemoryRepository()
	repo.AddUser("rina@mhs.example", "Rina", Attendee,
		"kuda baterai staples benar")
	s := NewService(repo, c.now)
	for range 5 {
		s.Login(ctx(), "rina@mhs.example", "tebakan", ip)
	}
	// Kata sandi benar pun ditolak selama diblokir.
	_, _, err := s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", ip)
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("percobaan ke-6: err = %v", err)
	}
	if d := s.RetryAfter("rina@mhs.example", ip); d != 15*time.Minute {
		t.Errorf("RetryAfter = %v", d)
	}
	c.add(16 * time.Minute)
	if _, _, err := s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", ip); err != nil {
		t.Errorf("setelah jendela berakhir: err = %v", err)
	}
}

func TestPasswordHash(t *testing.T) {
	h := HashPassword("kuda baterai staples benar")
	if ok, err := CheckPassword("kuda baterai staples benar",
		h); !ok || err != nil {
		t.Errorf("kata sandi benar ditolak: %v", err)
	}
	if ok, _ := CheckPassword("kuda baterai staples salah", h); ok {
		t.Error("kata sandi salah diterima")
	}
}

func TestLoginRateLimitPerIP(t *testing.T) {
	c := newClock()
	repo := NewMemoryRepository()
	repo.AddUser("rina@mhs.example", "Rina", Attendee,
		"kuda baterai staples benar")
	s := NewService(repo, c.now)
	// Satu IP menebak 50 akun berbeda, masing-masing sekali: lapis
	// per email tidak pernah terpicu, lapis per IP yang menghentikan.
	for i := range 50 {
		s.Login(ctx(), fmt.Sprintf("korban%d@mhs.example", i), "123", ip)
	}
	_, _, err := s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", ip)
	if !errors.Is(err, ErrTooManyAttempts) {
		t.Fatalf("IP penebak: err = %v", err)
	}
	// Pengguna yang sama dari alamat lain tidak terdampak.
	if _, _, err := s.Login(ctx(), "rina@mhs.example",
		"kuda baterai staples benar", "198.51.100.7"); err != nil {
		t.Errorf("IP lain: err = %v", err)
	}
}

func TestLoginCanceledWhileWaiting(t *testing.T) {
	repo := NewMemoryRepository()
	repo.AddUser("rina@mhs.example", "Rina", Attendee,
		"kuda baterai staples benar")
	s := NewService(repo, time.Now)
	for range cap(s.hashing) { // semua slot hashing sedang terpakai
		s.hashing <- struct{}{}
	}
	c, cancel := context.WithTimeout(ctx(), 50*time.Millisecond)
	defer cancel()
	_, _, err := s.Login(c, "rina@mhs.example",
		"kuda baterai staples benar", ip)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, seharusnya menyerah saat ctx habis", err)
	}
}

func TestCheckPasswordRejectsBadParams(t *testing.T) {
	h := HashPassword("kuda baterai staples benar")
	for _, bad := range []string{
		strings.Replace(h, "t=2", "t=0", 1),
		strings.Replace(h, "p=1", "p=0", 1),
		strings.Replace(h, "m=19456", "m=9999999", 1),
	} {
		if ok, err := CheckPassword("x", bad); ok || err == nil {
			t.Errorf("CheckPassword(%q) = %v, %v", bad, ok, err)
		}
	}
}
