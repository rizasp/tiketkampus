package order

import (
	"context"
	"time"

	"tiketkampus/internal/pass"
)

// MaxPerOrder adalah jumlah tiket maksimum dalam satu pesanan.
const MaxPerOrder = 4

// MaxPerPerson adalah jumlah tiket sejenis yang boleh dipegang satu
// akun, lunas atau belum. Tanpa ini satu akun dapat menahan seluruh
// kuota tanpa membayar (Subbab 19.1).
const MaxPerPerson = 4

type Service struct {
	repo Repository
	now  func() time.Time
	// Pass menandatangani e-tiket; nil = QR berisi kodenya saja.
	Pass *pass.Signer
}

func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

func (s *Service) TicketTypes(ctx context.Context,
	eventID int) ([]TicketType, error) {
	return s.repo.TicketTypes(ctx, eventID)
}

// Place memvalidasi masukan, lalu menyerahkan pemesanan ke repository.
// Aturan yang bergantung pada data terkunci (sisa kuota, waktu acara)
// diperiksa di dalam transaksi oleh repository. userID berasal dari
// sesi, tidak pernah dari badan request.
func (s *Service) Place(ctx context.Context, userID int, in PlaceInput,
	key string) (Order, error) {
	if err := validate(in); err != nil {
		return Order{}, err
	}
	return s.signed(s.repo.Place(ctx, userID, in, key, s.now()))
}

// signed melengkapi pesanan lunas dengan e-tiket bertanda tangan. Tanda
// tangannya tidak disimpan: isi yang sama selalu menghasilkan tanda
// tangan yang sama.
func (s *Service) signed(o Order, err error) (Order, error) {
	if err == nil && s.Pass != nil && o.Status == "paid" {
		o.Passes = s.Pass.SignAll(o.Event.ID, o.TicketTypeID, o.Tickets)
	}
	return o, err
}

// Enqueue menerima pesanan untuk dikerjakan nanti. Yang dapat
// diperiksa sekarang diperiksa sekarang.
func (s *Service) Enqueue(ctx context.Context, userID int, in PlaceInput,
	key string) (Request, error) {
	if err := validate(in); err != nil {
		return Request{}, err
	}
	return s.repo.Enqueue(ctx, userID, in, key)
}

func (s *Service) Queued(ctx context.Context, typeID int) (bool, error) {
	return s.repo.Queued(ctx, typeID)
}

func (s *Service) Request(ctx context.Context, id string,
	userID int) (Request, error) {
	return s.repo.Request(ctx, id, userID)
}

func validate(in PlaceInput) error {
	errs := ValidationError{}
	if in.TicketTypeID < 1 {
		errs["ticket_type_id"] = "wajib diisi"
	}
	if in.Quantity < 1 || in.Quantity > MaxPerOrder {
		errs["quantity"] = "harus antara 1 dan 4"
	}
	if len(errs) > 0 {
		return errs
	}
	return nil
}

// sellable memutuskan apakah quantity tiket boleh dijual kepada orang
// yang sudah memegang held tiket sejenis. Fungsi ini murni: yang membaca
// dan mengunci datanya adalah repository.
func sellable(startsAt, now time.Time, left, held, quantity int) error {
	switch {
	case !startsAt.After(now):
		return ErrSalesClosed
	case held+quantity > MaxPerPerson:
		return ErrPersonLimit
	case left < quantity:
		return ErrSoldOut
	}
	return nil
}

// MaxLimit adalah ukuran halaman terbesar daftar pesanan.
const MaxLimit = 100

// ByUser mengembalikan satu halaman pesanan milik userID, terbaru
// dulu, beserta ID untuk halaman berikutnya (0 = halaman terakhir).
func (s *Service) ByUser(ctx context.Context, userID, before,
	limit int) ([]Order, int, error) {
	limit = min(max(limit, 1), MaxLimit)
	orders, err := s.repo.ByUser(ctx, userID, before, limit+1)
	for i, o := range orders {
		orders[i], _ = s.signed(o, nil)
	}
	if err != nil || len(orders) <= limit {
		return orders, 0, err
	}
	return orders[:limit], orders[limit-1].ID, nil
}

func (s *Service) Get(ctx context.Context, orderID, userID int) (Order,
	error) {
	return s.signed(s.repo.Get(ctx, orderID, userID))
}

func (s *Service) Cancel(ctx context.Context, orderID, userID int) error {
	return s.repo.Cancel(ctx, orderID, userID)
}

func (s *Service) Extend(ctx context.Context, orderID, userID int) (Order,
	error) {
	return s.repo.Extend(ctx, orderID, userID)
}
