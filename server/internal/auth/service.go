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

	"tiketkampus/internal/observe"
)

const (
	// IdleTimeout: sesi berakhir bila tidak dipakai selama ini.
	IdleTimeout = 24 * time.Hour
	// AbsoluteTimeout: sesi berakhir sejak login, dipakai atau tidak.
	AbsoluteTimeout = 7 * 24 * time.Hour
	// DeviceLifetime: selama ini sebuah browser tetap dikenal.
	DeviceLifetime = 180 * 24 * time.Hour
	// HashWait: paling lama menunggu giliran hashing (Subbab 21.10).
	HashWait = 3 * time.Second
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
	byKnown *limiter      // jatah sendiri untuk perangkat yang dikenal
	hashing chan struct{} // semafor: batasi hashing serentak
	dummy   string        // hash palsu untuk email yang tidak ada
}

func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{
		repo:    repo,
		now:     now,
		byEmail: newLimiter(5, 15*time.Minute),
		byIP:    newLimiter(50, time.Hour),
		byKnown: newLimiter(5, 15*time.Minute),
		// Setiap hashing argon2id memakai 19 MiB. Tanpa batas, seribu
		// login serentak meminta 19 GB memori. Slotnya hanya separuh
		// core, supaya membaca dan memesan tetap kebagian CPU.
		hashing: make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2)),
		dummy:   HashPassword(rand.Text()),
	}
}

// acquire mengambil satu slot hashing. Yang menunggu lebih lama dari
// HashWait ditolak selagi pengirimnya masih mendengarkan: hash untuk
// orang yang sudah menyerah hanya memperpanjang antrean orang lain.
func (s *Service) acquire(ctx context.Context) (err error) {
	start := time.Now()
	ctx, span := observe.Start(ctx, "antre memeriksa kata sandi")
	defer func() {
		observe.HashWait.Observe(time.Since(start).Seconds())
		observe.End(span, err)
	}()
	late := time.NewTimer(HashWait)
	defer late.Stop()
	select {
	case s.hashing <- struct{}{}:
		return nil
	case <-late.C:
		return ErrBusy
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
	_, span := observe.Start(ctx, "argon2id")
	defer span.End()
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
	if !validName(in.Name) {
		errs["name"] = nameRule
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

const nameRule = "wajib diisi, maksimal 100 karakter"

func validName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 1 && n <= 100
}

// Rename memperbaiki nama atas permintaan pemiliknya.
func (s *Service) Rename(ctx context.Context, u User,
	name string) (User, error) {
	name = strings.TrimSpace(name)
	if !validName(name) {
		return User{}, ValidationError{"name": nameRule}
	}
	u.Name = name
	return u, s.repo.Rename(ctx, u.ID, name)
}

// Confirm meminta kata sandi sekali lagi sebelum data diunduh atau
// dihapus: laptop yang ditinggal terbuka belum tentu dipegang pemiliknya.
func (s *Service) Confirm(ctx context.Context, u User,
	password string) error {
	key, now := "konfirmasi "+u.Email, s.now()
	limits := []limit{{s.byKnown, key}}
	if wait := longest(limits, now); wait > 0 {
		return Locked{wait}
	}
	_, hash, err := s.repo.UserByEmail(ctx, u.Email)
	if err != nil {
		return err
	}
	ok, err := s.check(ctx, password, hash)
	if err == nil && !ok {
		s.byKnown.fail(key, now)
		return ErrInvalidCredentials
	}
	return err
}

// Login memeriksa kata sandi dan membuat sesi baru. Token yang
// dikembalikan hanya dikirim ke klien; yang disimpan hanya hash-nya.
func (s *Service) Login(ctx context.Context, try Attempt) (Login, error) {
	email, now := normalizeEmail(try.Email), s.now()
	device := tokenHash(try.Device)
	known, err := s.repo.KnownDevice(ctx, device, email,
		now.Add(-DeviceLifetime))
	if err != nil {
		return Login{}, err
	}
	// Perangkat yang dikenal punya jatahnya sendiri. Tebakan orang lain,
	// dari alamat yang sama sekalipun, tidak mengunci pemilik akun.
	limits := []limit{{s.byEmail, email}, {s.byIP, try.IP}}
	if known {
		limits = []limit{{s.byKnown, email + " " + string(device)}}
	}
	if wait := longest(limits, now); wait > 0 {
		return Login{}, Locked{wait}
	}
	u, hash, err := s.repo.UserByEmail(ctx, email)
	if err != nil {
		return Login{}, err
	}
	if hash == "" {
		// Email tidak ada (atau pembeli tamu tanpa kata sandi): tetap
		// hitung satu hash agar waktu jawabnya sama dengan kata sandi
		// salah, sehingga keberadaan akun tidak dapat ditebak.
		hash = s.dummy
	}
	ok, err := s.check(ctx, try.Password, hash)
	if err != nil {
		return Login{}, err
	}
	if !ok || hash == s.dummy {
		for _, l := range limits {
			l.fail(l.key, now)
		}
		return Login{}, ErrInvalidCredentials
	}
	// Hitungan per IP tidak dihapus, agar penyerang tidak dapat
	// "mengosongkannya" dengan sesekali login ke akunnya sendiri.
	limits[0].success(limits[0].key)

	got := Login{User: u, Token: rand.Text()} // 130 bit acak, base32
	err = s.repo.CreateSession(ctx, tokenHash(got.Token), u.ID, now,
		now.Add(AbsoluteTimeout))
	if err == nil && !known {
		got.Device = rand.Text()
		err = s.repo.AddDevice(ctx, tokenHash(got.Device), u.ID, now)
	}
	return got, err
}

// limit adalah satu pembatas beserta kunci yang dihitungnya.
type limit struct {
	*limiter
	key string
}

// longest: berapa lama lagi login ditolak; nol berarti boleh.
func longest(limits []limit, now time.Time) time.Duration {
	var wait time.Duration
	for _, l := range limits {
		if blocked, until := l.blocked(l.key, now); blocked {
			wait = max(wait, until.Sub(now))
		}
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
