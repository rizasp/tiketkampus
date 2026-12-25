// Package order memuat jenis tiket, pesanan, dan aturan pemesanan.
package order

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"tiketkampus/internal/event"
)

// TicketType adalah jenis tiket dari paket event (Bab 7).
type TicketType = event.TicketType

// EventInfo adalah ringkasan acara di dalam pesanan. Pemilik tiket
// tetap dapat melihatnya setelah acaranya lewat dan hilang dari daftar.
type EventInfo struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
}

// Order adalah pesanan beberapa tiket dari satu jenis.
type Order struct {
	ID           int       `json:"id"`
	Event        EventInfo `json:"event"`
	TicketTypeID int       `json:"ticket_type_id"`
	TicketType   string    `json:"ticket_type"` // nama jenis tiket
	Quantity     int       `json:"quantity"`
	UnitPrice    int       `json:"unit_price"`
	Total        int       `json:"total"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	Tickets      []string  `json:"tickets"` // kosong sampai lunas
	// Passes adalah kode yang sama, ditandatangani: isi QR (Bab 26).
	Passes []string `json:"passes,omitempty"`
	// Deadline hanya ada selama pesanan menunggu pembayaran.
	Deadline Deadline `json:"deadline,omitzero"`
	// Replayed: pesanan ini dibuat oleh request sebelumnya dengan
	// Idempotency-Key yang sama, bukan oleh request ini.
	Replayed bool `json:"-"`
}

// Deadline adalah batas pembayaran. Klien menghitung mundur dari
// ExpiresIn: jam di ponsel pengguna belum tentu benar.
type Deadline struct {
	ExpiresAt time.Time `json:"expires_at"`
	ExpiresIn int       `json:"expires_in"` // detik, menurut server
	CanExtend bool      `json:"can_extend"`
}

const (
	Window        = 30 * time.Minute // waktu membayar sejak memesan
	Extension     = 10 * time.Minute // waktu baru setiap perpanjangan
	MaxExtensions = 10               // sesuai WCAG 2.2.1
	// Grace memberi waktu bagi kabar pembayaran yang masih di jalan.
	Grace = 2 * time.Minute
)

// Payment adalah isi pesan "payment.received" dari layanan pembayaran.
type Payment struct {
	ID      string `json:"payment_id"` // sama bila kabarnya diulang
	OrderID int    `json:"order_id"`
	Amount  int    `json:"amount"`
}

// Request adalah satu tempat di antrean penjualan.
type Request struct {
	ID       string `json:"id"`
	State    string `json:"state"`              // queued, succeeded, atau failed
	Position int    `json:"position,omitempty"` // 1 = giliran berikutnya
	OrderID  int    `json:"order_id,omitempty"`
	Problem  string `json:"problem,omitempty"` // mis. "sold-out"
}

// PlaceInput adalah data pemesanan dari klien. Sejak Bab 9 pembeli
// tidak lagi mengirim email dan nama: identitasnya diambil dari sesi.
type PlaceInput struct {
	TicketTypeID int `json:"ticket_type_id"`
	Quantity     int `json:"quantity"`
}

var (
	ErrTicketTypeNotFound = errors.New("jenis tiket tidak ditemukan")
	ErrSoldOut            = errors.New("tiket habis")
	ErrPersonLimit        = errors.New("batas tiket per orang tercapai")
	ErrSalesClosed        = errors.New("penjualan sudah ditutup")
	ErrOrderNotFound      = errors.New("pesanan tidak ditemukan")
	ErrNotCancellable     = errors.New("pesanan tidak dapat dibatalkan")
	ErrNotPayable         = errors.New("pesanan tidak menunggu pembayaran")
	ErrNotExtendable      = errors.New("batas waktu tidak dapat diperpanjang")
	// ErrKeyReused: Idempotency-Key yang sama dipakai untuk isi
	// request yang berbeda.
	ErrKeyReused = errors.New("Idempotency-Key dipakai ulang")
)

// requestHash adalah sidik jari isi request untuk Idempotency-Key.
// Dua request dengan isi sama menghasilkan hash yang sama, berapa pun
// urutan field atau spasi di JSON aslinya.
func requestHash(in PlaceInput) []byte {
	h := sha256.Sum256(fmt.Appendf(nil, "%d:%d", in.TicketTypeID,
		in.Quantity))
	return h[:]
}

// ValidationError memuat pesan kesalahan per field masukan.
type ValidationError map[string]string

func (v ValidationError) Error() string { return "masukan tidak valid" }

// Repository adalah kontrak penyimpanan pesanan.
type Repository interface {
	TicketTypes(ctx context.Context, eventID int) ([]TicketType, error)
	// Place membuat pesanan secara atomik: kuota diperiksa dan
	// dikurangi, pesanan dan e-tiket dibuat, atau tidak sama sekali.
	// Bila key tidak kosong dan pesanan dengan key itu sudah ada,
	// pesanan lama dikembalikan dengan Replayed = true.
	Place(ctx context.Context, userID int, in PlaceInput, key string,
		now time.Time) (Order, error)
	// ByUser mengembalikan paling banyak limit pesanan milik satu
	// pengguna dengan ID < before (0 = dari yang terbaru), terbaru dulu.
	ByUser(ctx context.Context, userID, before, limit int) ([]Order,
		error)
	// Get mengembalikan pesanan orderID hanya bila milik userID.
	Get(ctx context.Context, orderID, userID int) (Order, error)
	// Cancel melepas pesanan milik userID yang belum dibayar, atau
	// pesanan gratis.
	Cancel(ctx context.Context, orderID, userID int) error
	// Extend menambah waktu pembayaran, paling banyak MaxExtensions kali.
	Extend(ctx context.Context, orderID, userID int) (Order, error)
	// Queued menjawab apakah jenis tiket ini dijual lewat antrean.
	Queued(ctx context.Context, ticketTypeID int) (bool, error)
	// Enqueue mencatat tempat di antrean; key yang sama mendapat tempat
	// yang sama.
	Enqueue(ctx context.Context, userID int, in PlaceInput,
		key string) (Request, error)
	Request(ctx context.Context, id string, userID int) (Request, error)
}
