package web

import (
	"context"
	"testing"
	"time"

	"tiketkampus/internal/auth"
)

// TestLoginBehindProxy: di belakang proxy, semua request datang dari
// satu alamat TCP. Penebak tidak boleh ikut mengunci pengguna lain, dan
// tidak dapat berganti alamat dengan mengarang headernya sendiri.
func TestLoginBehindProxy(t *testing.T) {
	h := newTestApp(t, func(a *App) { a.BehindProxy = true })
	try := func(email, password, forwarded string) int {
		return do(h, "POST", "/api/v1/sessions", `{"email":"`+email+
			`","password":"`+password+`"}`, nil,
			"X-Forwarded-For: "+forwarded).Code
	}
	guess := func(i int) int { // alamat karangan, lalu yang ditulis proxy
		n := string(rune('a'+i/26)) + string(rune('a'+i%26))
		return try(n+"@mhs.example", "tebakan", "192.0.2."+n+", 192.0.2.10")
	}
	for i := range 50 {
		guess(i)
	}
	if code := guess(50); code != 429 {
		t.Errorf("penebak ke-51: %d, seharusnya 429", code)
	}
	if code := try("rina@mhs.example", pw, "198.51.100.7"); code != 201 {
		t.Errorf("Rina dari alamat lain: %d, seharusnya 201", code)
	}
}

// fullRepo menirukan antrean login yang penuh selama full bernilai true.
type fullRepo struct {
	auth.Repository
	full bool
}

func (r *fullRepo) UserByEmail(ctx context.Context, email string) (
	auth.User, string, error) {
	if r.full {
		return auth.User{}, "", auth.ErrBusy
	}
	return r.Repository.UserByEmail(ctx, email)
}

func (r *fullRepo) CreateUser(context.Context, auth.RegisterInput,
	string) (auth.User, error) {
	return auth.User{}, auth.ErrBusy
}

// TestBusy: bila antrean login penuh, semua yang memerlukan hashing
// dijawab 503 beserta kapan boleh mencoba lagi, bukan 500.
func TestBusy(t *testing.T) {
	users := auth.NewMemoryRepository()
	users.AddUser("rina@mhs.example", "Rina", auth.Attendee, pw)
	repo := &fullRepo{Repository: users}
	h := newTestApp(t, func(a *App) {
		a.Limiter, a.Auth = nil, auth.NewService(repo, time.Now)
	})
	c := login(t, h, "rina@mhs.example")
	repo.full = true
	for path, body := range map[string]string{
		"/users":            `{"email":"b@mhs.example","name":"B",`,
		"/users/me/export":  "{",
		"/users/me/erasure": "{",
		"/sessions":         `{"email":"rina@mhs.example",`,
	} {
		rec := do(h, "POST", "/api/v1"+path, body+`"password":"`+pw+`"}`, c)
		if rec.Code != 503 || rec.Header().Get("Retry-After") == "" {
			t.Errorf("%s: %d %v", path, rec.Code, rec.Header())
		}
	}
}
