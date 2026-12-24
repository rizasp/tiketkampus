// Package event memuat model, aturan bisnis, dan penyimpanan acara.
package event

import (
	"context"
	"errors"
	"time"
)

// Event adalah acara kampus yang tiketnya dijual.
type Event struct {
	ID          int          `json:"id"`
	Title       string       `json:"title"`
	Venue       string       `json:"venue"`
	StartsAt    time.Time    `json:"starts_at"`
	Description string       `json:"description"`
	Category    string       `json:"category"`
	TicketTypes []TicketType `json:"-"` // hanya di daftar; lihat web.eventItem
	OrganizerID int          `json:"organizer_id"`
	PosterKey   string       `json:"-"` // kunci di object storage
	Version     int          `json:"-"` // dikirim sebagai ETag
}

// TicketType adalah satu jenis tiket sebuah acara.
type TicketType struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Price int    `json:"price"`     // rupiah
	Left  int    `json:"remaining"` // sisa kuota
}

// Position adalah posisi sebuah acara dalam urutan (StartsAt, ID).
// Paging keyset melanjutkan daftar tepat setelah posisi ini.
type Position struct {
	StartsAt time.Time
	ID       int
}

// ListFilter memilih acara mendatang untuk satu halaman daftar.
type ListFilter struct {
	Now   time.Time // hanya acara yang dimulai setelah Now
	Query string    // potongan judul, tidak sensitif huruf besar-kecil
	After *Position // nil = halaman pertama
	Limit int
}

// Patch memuat field acara yang boleh diubah lewat PATCH. Field nil
// berarti "tidak diubah" (JSON Merge Patch, RFC 7396).
type Patch struct {
	Title       *string    `json:"title"`
	Venue       *string    `json:"venue"`
	StartsAt    *time.Time `json:"starts_at"`
	Description *string    `json:"description"`
}

// Info adalah satu tanya-jawab dari panitia, mis. soal parkir.
type Info struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

var (
	// ErrNotFound dikembalikan bila acara dengan ID tertentu tidak ada.
	ErrNotFound = errors.New("acara tidak ditemukan")
	// ErrVersionMismatch: acara sudah diubah orang lain sejak dibaca.
	ErrVersionMismatch = errors.New("versi acara tidak cocok")
)

// ValidationError memuat pesan kesalahan per field masukan.
type ValidationError map[string]string

func (v ValidationError) Error() string { return "masukan tidak valid" }

// Repository adalah kontrak penyimpanan acara. Ada dua implementasi:
// PostgresRepository untuk aplikasi dan MemoryRepository untuk test.
type Repository interface {
	// List mengembalikan paling banyak f.Limit acara yang cocok,
	// terurut menurut (StartsAt, ID) dan dimulai setelah f.After.
	List(ctx context.Context, f ListFilter) ([]Event, error)
	Get(ctx context.Context, id int) (Event, error)
	// Update menerapkan p hanya bila versi acara masih version,
	// lalu menaikkan versinya. Pemeriksaan dan penulisan atomik.
	Update(ctx context.Context, id, version int, p Patch) (Event, error)
	// Info membaca tanya-jawab acara; SetInfo mengganti semuanya
	// dengan pemeriksaan versi yang sama seperti Update.
	Info(ctx context.Context, id int) ([]Info, error)
	SetInfo(ctx context.Context, id, version int, items []Info) (Event,
		error)
	// SetPoster mencatat kunci objek poster sebuah acara.
	SetPoster(ctx context.Context, id int, key string) error
}
