package event

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

// failingRepo adalah repository palsu: cukup memenuhi interface
// Repository untuk menguji Service tanpa basis data.
type failingRepo struct{}

func (failingRepo) List(context.Context, ListFilter) ([]Event, error) {
	return nil, errors.New("koneksi terputus")
}

func (failingRepo) Update(context.Context, int, int, Patch) (Event,
	error) {
	return Event{}, ErrNotFound
}

func (failingRepo) Get(context.Context, int) (Event, error) {
	return Event{}, ErrNotFound
}

func (failingRepo) Info(context.Context, int) ([]Info, error) {
	return nil, ErrNotFound
}

func (failingRepo) SetInfo(context.Context, int, int, []Info) (Event,
	error) {
	return Event{}, ErrNotFound
}

func (failingRepo) SetPoster(context.Context, int, string) error {
	return ErrNotFound
}

func TestListPropagatesError(t *testing.T) {
	s := NewService(failingRepo{}, time.Now)
	if _, _, err := s.List(context.Background(), "", nil, 9); err == nil {
		t.Error("kesalahan repository seharusnya diteruskan")
	}
}

func TestListFiltersPast(t *testing.T) {
	now := func() time.Time {
		return time.Date(2027, 1, 21, 0, 0, 0, 0, wib)
	}
	// Data dibuat 1 Januari: acara 1 (15 Jan) dan 4 sudah lewat.
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, wib)
	s := NewService(NewMemoryRepository(SeedAt(start)), now)
	got, _, _ := s.List(context.Background(), "", nil, 9)
	if len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("acara mendatang = %+v", got)
	}
}

func TestListPages(t *testing.T) {
	start := time.Date(2027, 1, 1, 0, 0, 0, 0, wib)
	seed := SeedAt(start)
	// Acara 5 dimulai bersamaan dengan acara 2: urutan ditentukan ID.
	seed = append(seed, Event{ID: 5, Title: "Konser Kedua",
		StartsAt: seed[1].StartsAt})
	s := NewService(NewMemoryRepository(seed),
		func() time.Time { return start })
	var got []int
	var after *Position
	for range 10 { // pengaman agar loop pasti berhenti
		page, next, err := s.List(context.Background(), "", after, 2)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range page {
			got = append(got, e.ID)
		}
		if after = next; next == nil {
			break
		}
	}
	if fmt.Sprint(got) != "[1 2 5 3]" {
		t.Errorf("urutan lintas halaman = %v, seharusnya [1 2 5 3]", got)
	}
	page, _, _ := s.List(context.Background(), "KONSER", nil, 10)
	if len(page) != 2 {
		t.Errorf("cari KONSER: %d acara, seharusnya 2", len(page))
	}
}

func TestUpdateValidatesAndChecksVersion(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, wib)
	s := NewService(NewMemoryRepository(SeedAt(now)),
		func() time.Time { return now })
	ctx := context.Background()
	empty, past := " ", now.Add(-time.Hour)
	_, err := s.Update(ctx, 1, 1, Patch{Title: &empty, StartsAt: &past})
	var verr ValidationError
	if !errors.As(err, &verr) || len(verr) != 2 {
		t.Errorf("validasi: err = %v", err)
	}
	venue := "Aula Barat"
	e, err := s.Update(ctx, 1, 1, Patch{Venue: &venue})
	if err != nil || e.Venue != venue || e.Version != 2 ||
		e.Title != "Seminar Nasional Teknologi Web" {
		t.Errorf("Update = %+v, %v", e, err)
	}
	// Versi 1 sudah usang: perubahan kedua dengan versi lama ditolak.
	if _, err := s.Update(ctx, 1, 1, Patch{Venue: &venue}); !errors.Is(
		err, ErrVersionMismatch) {
		t.Errorf("versi usang: err = %v", err)
	}
}
