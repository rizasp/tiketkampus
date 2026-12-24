package event

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxLimit adalah ukuran halaman terbesar yang boleh diminta klien.
const MaxLimit = 100

// Service memuat aturan bisnis acara. Handler HTTP hanya memanggil
// Service dan tidak pernah menyentuh Repository secara langsung.
type Service struct {
	repo Repository
	now  func() time.Time // disuntikkan agar test tidak bergantung jam
}

func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// Started melaporkan apakah acara sudah dimulai atau sudah lewat.
func (s *Service) Started(e Event) bool {
	return !e.StartsAt.After(s.now())
}

// List mengembalikan satu halaman acara mendatang. Hasil kedua adalah
// posisi untuk halaman berikutnya, atau nil bila ini halaman terakhir.
// Repository diminta satu baris lebih banyak dari limit: bila baris
// itu ada, masih ada halaman berikutnya.
func (s *Service) List(ctx context.Context, query string,
	after *Position, limit int) ([]Event, *Position, error) {
	limit = min(max(limit, 1), MaxLimit)
	events, err := s.repo.List(ctx, ListFilter{Now: s.now(),
		Query: strings.TrimSpace(query), After: after, Limit: limit + 1})
	if err != nil || len(events) <= limit {
		return events, nil, err
	}
	events = events[:limit]
	last := events[limit-1]
	return events, &Position{last.StartsAt, last.ID}, nil
}

// Get mengembalikan satu acara, termasuk yang sudah lewat.
func (s *Service) Get(ctx context.Context, id int) (Event, error) {
	return s.repo.Get(ctx, id)
}

// Fresh sama dengan Get, tetapi tidak pernah dari cache.
func (s *Service) Fresh(ctx context.Context, id int) (Event, error) {
	if c, ok := s.repo.(*Cached); ok {
		return c.Fresh(ctx, id)
	}
	return s.repo.Get(ctx, id)
}

// Update memvalidasi perubahan, lalu menyimpannya bila acara belum
// diubah orang lain sejak versi version dibaca. Pemeriksaan hak
// (siapa boleh mengubah acara mana) dilakukan pemanggil.
func (s *Service) Update(ctx context.Context, id, version int,
	p Patch) (Event, error) {
	errs := ValidationError{}
	text := func(field string, v *string, maxLen int, required bool) {
		switch {
		case v == nil:
		case required && strings.TrimSpace(*v) == "":
			errs[field] = "tidak boleh kosong"
		case utf8.RuneCountInString(*v) > maxLen:
			errs[field] = "terlalu panjang"
		}
	}
	text("title", p.Title, 120, true)
	text("venue", p.Venue, 120, true)
	text("description", p.Description, 2000, false)
	if p.StartsAt != nil && !p.StartsAt.After(s.now()) {
		errs["starts_at"] = "harus di masa depan"
	}
	if len(errs) > 0 {
		return Event{}, errs
	}
	return s.repo.Update(ctx, id, version, p)
}

// MaxInfo adalah jumlah tanya-jawab terbanyak untuk satu acara.
const MaxInfo = 30

func (s *Service) Info(ctx context.Context, id int) ([]Info, error) {
	return s.repo.Info(ctx, id)
}

// SetInfo memvalidasi lalu mengganti seluruh tanya-jawab acara.
func (s *Service) SetInfo(ctx context.Context, id, version int,
	items []Info) (Event, error) {
	bad := len(items) > MaxInfo
	for i := range items {
		x := &items[i]
		x.Question = strings.TrimSpace(x.Question)
		x.Answer = strings.TrimSpace(x.Answer)
		bad = bad || x.Question == "" || x.Answer == "" ||
			utf8.RuneCountInString(x.Question) > 200 ||
			utf8.RuneCountInString(x.Answer) > 1000
	}
	if bad {
		return Event{}, ValidationError{"items": fmt.Sprintf("paling "+
			"banyak %d; question 1-200 dan answer 1-1.000 karakter",
			MaxInfo)}
	}
	return s.repo.SetInfo(ctx, id, version, items)
}

// SetPoster mencatat poster acara. Pemeriksaan hak dilakukan
// pemanggil sebelum method ini.
func (s *Service) SetPoster(ctx context.Context, id int,
	key string) error {
	return s.repo.SetPoster(ctx, id, key)
}
