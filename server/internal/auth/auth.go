// Package auth memuat pengguna, kata sandi, sesi, dan peran.
package auth

import (
	"context"
	"errors"
	"time"
)

type Role string

const (
	Attendee  Role = "attendee"
	Organizer Role = "organizer"
	Admin     Role = "admin"
)

// User adalah pengguna yang sudah terautentikasi.
type User struct {
	ID    int    `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name"`
	Role  Role   `json:"role"`
}

// RegisterInput adalah data pendaftaran dari klien.
type RegisterInput struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

var (
	ErrEmailTaken         = errors.New("email sudah terdaftar")
	ErrInvalidCredentials = errors.New("email atau kata sandi salah")
	ErrNoSession          = errors.New("sesi tidak ada atau kedaluwarsa")
	ErrTooManyAttempts    = errors.New("terlalu banyak percobaan gagal")
)

// Locked: percobaan login ditolak selama Wait. errors.Is mengenalinya
// sebagai ErrTooManyAttempts.
type Locked struct{ Wait time.Duration }

// ErrBusy: terlalu banyak orang masuk bersamaan. Bukan salah pengirim.
var ErrBusy = errors.New("antrean login penuh")

func (Locked) Error() string        { return ErrTooManyAttempts.Error() }
func (Locked) Is(target error) bool { return target == ErrTooManyAttempts }

// Attempt adalah satu percobaan login. Device adalah isi cookie
// perangkat, kosong bila browser ini belum pernah berhasil masuk.
type Attempt struct{ Email, Password, IP, Device string }

// Login adalah hasil login yang berhasil. Device terisi hanya bila
// browsernya baru dikenal dan perlu diberi cookie.
type Login struct {
	User          User
	Token, Device string
}

// ValidationError memuat pesan kesalahan per field masukan.
type ValidationError map[string]string

func (v ValidationError) Error() string { return "masukan tidak valid" }

// Session adalah sesi yang tersimpan, dicari lewat hash tokennya.
type Session struct {
	User       User
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// Repository adalah kontrak penyimpanan pengguna dan sesi.
type Repository interface {
	// CreateUser mengembalikan ErrEmailTaken bila email sudah ada.
	CreateUser(ctx context.Context, in RegisterInput,
		hash string) (User, error)
	// UserByEmail mengembalikan hash kosong (tanpa kesalahan) bila
	// email tidak terdaftar atau pengguna adalah pembeli tamu.
	UserByEmail(ctx context.Context, email string) (User, string, error)
	Rename(ctx context.Context, userID int, name string) error
	CreateSession(ctx context.Context, tokenHash []byte, userID int,
		now, expires time.Time) error
	// Session mengembalikan ErrNoSession bila hash tidak dikenal.
	Session(ctx context.Context, tokenHash []byte) (Session, error)
	TouchSession(ctx context.Context, tokenHash []byte,
		now time.Time) error
	DeleteSession(ctx context.Context, tokenHash []byte) error
	// KnownDevice: apakah perangkat ini pernah masuk sebagai email,
	// sesudah waktu since.
	KnownDevice(ctx context.Context, deviceHash []byte, email string,
		since time.Time) (bool, error)
	AddDevice(ctx context.Context, deviceHash []byte, userID int,
		now time.Time) error
}

type userKey struct{}

// WithUser menyimpan pengguna yang sudah terautentikasi di context,
// agar lapisan di bawah handler (mis. resolver GraphQL) dapat
// membacanya tanpa menerima *http.Request.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// UserFrom mengambil pengguna dari context; ok false bila tidak ada.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}
