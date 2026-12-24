package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"net/mail"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// IdleTimeout: sesi berakhir bila tidak dipakai selama ini.
	IdleTimeout = 24 * time.Hour
	// AbsoluteTimeout: sesi berakhir sejak login, dipakai atau tidak.
	AbsoluteTimeout = 7 * 24 * time.Hour
	// touchEvery membatasi penulisan last_seen_at ke basis data.
	touchEvery = time.Minute

	minPassword = 15  // NIST SP 800-63B-4, kata sandi tanpa MFA
	maxPassword = 128 // membatasi kerja hashing per request
)

// commonPasswords adalah contoh kecil daftar tolak. Aplikasi
// sungguhan memakai daftar yang jauh lebih besar (Latihan 15).
var commonPasswords = map[string]bool{
	"123456789012345": true, "passwordpassword": true,
	"qwertyuiopasdfgh": true, "tiketkampus12345": true,
}

type Service struct {
	repo    Repository
	now     func() time.Time
	byEmail *limiter      // melindungi satu akun dari tebakan
	byIP    *limiter      // membatasi satu alamat yang menebak banyak akun
	hashing chan struct{} // semafor: batasi hashing serentak
	dummy   string        // hash palsu untuk email yang tidak ada
}

func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{
		repo:    repo,
		now:     now,
		byEmail: newLimiter(5, 15*time.Minute),
		byIP:    newLimiter(50, time.Hour),
		// Setiap hashing argon2id memakai 19 MiB. Tanpa batas, seribu
		// login serentak meminta 19 GB memori.
		hashing: make(chan struct{}, runtime.GOMAXPROCS(0)),
		dummy:   HashPassword(rand.Text()),
	}
}

// acquire mengambil satu slot hashing, atau menyerah bila request
// sudah dibatalkan (klien menutup koneksi, batas waktu habis) supaya
// goroutine tidak menumpuk saat login dibanjiri request.
func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.hashing <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) hash(ctx context.Context, pw string) (string, error) {
	if err := s.acquire(ctx); err != nil {
		return "", err
	}
	defer func() { <-s.hashing }()
	return HashPassword(pw), nil
}

func (s *Service) check(ctx context.Context, pw,
	encoded string) (bool, error) {
	if err := s.acquire(ctx); err != nil {
		return false, err
	}
	defer func() { <-s.hashing }()
	return CheckPassword(pw, encoded)
}

func normalizeEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}

// Register memvalidasi masukan lalu membuat pengguna berperan
// attendee. Peran lain hanya dapat diberikan oleh admin.
func (s *Service) Register(ctx context.Context,
	in RegisterInput) (User, error) {
	in.Email = normalizeEmail(in.Email)
	in.Name = strings.TrimSpace(in.Name)
	errs := ValidationError{}
	if a, err := mail.ParseAddress(in.Email); err != nil ||
		a.Address != in.Email {
		errs["email"] = "format email tidak valid"
	}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 100 {
		errs["name"] = "wajib diisi, maksimal 100 karakter"
	}
	n := utf8.RuneCountInString(in.Password)
	local, _, _ := strings.Cut(in.Email, "@")
	switch {
	case n < minPassword || n > maxPassword:
		errs["password"] = "panjang harus 15 sampai 128 karakter"
	case commonPasswords[strings.ToLower(in.Password)] ||
		len(local) >= 3 &&
			strings.Contains(strings.ToLower(in.Password), local):
		errs["password"] = "terlalu mudah ditebak"
	}
	if len(errs) > 0 {
		return User{}, errs
	}
	h, err := s.hash(ctx, in.Password)
	if err != nil {
		return User{}, err
	}
	return s.repo.CreateUser(ctx, in, h)
}

// Login memeriksa kata sandi dan membuat sesi baru. Token yang
// dikembalikan hanya dikirim ke klien; yang disimpan hanya hash-nya.
// ip adalah alamat klien, untuk lapis pembatas kedua.
func (s *Service) Login(ctx context.Context, email, password,
	ip string) (string, User, error) {
	email = normalizeEmail(email)
	now := s.now()
	if s.RetryAfter(email, ip) > 0 {
		return "", User{}, ErrTooManyAttempts
	}
	u, hash, err := s.repo.UserByEmail(ctx, email)
	if err != nil {
		return "", User{}, err
	}
	if hash == "" {
		// Email tidak ada (atau pembeli tamu tanpa kata sandi): tetap
		// hitung satu hash agar waktu jawabnya sama dengan kata sandi
		// salah, sehingga keberadaan akun tidak dapat ditebak.
		if _, err := s.check(ctx, password, s.dummy); err != nil {
			return "", User{}, err
		}
		s.fail(email, ip, now)
		return "", User{}, ErrInvalidCredentials
	}
	ok, err := s.check(ctx, password, hash)
	if err != nil {
		return "", User{}, err
	}
	if !ok {
		s.fail(email, ip, now)
		return "", User{}, ErrInvalidCredentials
	}
	// Hanya hitungan per email yang dihapus. Hitungan per IP tetap,
	// agar penyerang tidak dapat "mengosongkannya" dengan sesekali
	// login ke akunnya sendiri.
	s.byEmail.success(email)

	token := rand.Text() // 130 bit acak, base32
	err = s.repo.CreateSession(ctx, tokenHash(token), u.ID, now,
		now.Add(AbsoluteTimeout))
	if err != nil {
		return "", User{}, err
	}
	return token, u, nil
}

func (s *Service) fail(email, ip string, now time.Time) {
	s.byEmail.fail(email, now)
	s.byIP.fail(ip, now)
}

// RetryAfter memberi tahu berapa lama lagi pasangan email dan IP ini
// boleh mencoba login; nol berarti tidak sedang diblokir.
func (s *Service) RetryAfter(email, ip string) time.Duration {
	now := s.now()
	var wait time.Duration
	if b, until := s.byEmail.blocked(normalizeEmail(email), now); b {
		wait = until.Sub(now)
	}
	if b, until := s.byIP.blocked(ip, now); b && until.Sub(now) > wait {
		wait = until.Sub(now)
	}
	return wait
}

// Authenticate mengubah token dari cookie menjadi pengguna.
func (s *Service) Authenticate(ctx context.Context,
	token string) (User, error) {
	if token == "" {
		return User{}, ErrNoSession
	}
	h := tokenHash(token)
	sess, err := s.repo.Session(ctx, h)
	if err != nil {
		return User{}, err
	}
	now := s.now()
	if !now.Before(sess.ExpiresAt) ||
		!now.Before(sess.LastSeenAt.Add(IdleTimeout)) {
		_ = s.repo.DeleteSession(ctx, h) // sudah tidak berlaku
		return User{}, ErrNoSession
	}
	if now.Sub(sess.LastSeenAt) > touchEvery {
		if err := s.repo.TouchSession(ctx, h, now); err != nil {
			return User{}, err
		}
	}
	return sess.User, nil
}

// Logout menghapus sesi di server.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.repo.DeleteSession(ctx, tokenHash(token))
}

func tokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
