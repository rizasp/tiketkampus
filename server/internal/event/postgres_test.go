package event_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/event"
)

func TestPostgresRepository(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repo := event.NewPostgresRepository(pool)

	// Data awal relatif terhadap hari ini: 3 minggu lagi, acara 1
	// (2 minggu lagi) sudah lewat, tersisa acara 2 dan 3.
	after := time.Now().AddDate(0, 0, 21)
	got, err := repo.List(ctx, event.ListFilter{Now: after, Limit: 9})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != 2 || got[1].ID != 3 {
		t.Errorf("acara mendatang = %+v", got)
	}
	// Jenis tiket ikut terbaca, terurut dari yang termurah.
	if tt := got[0].TicketTypes; got[0].Category != "Konser" ||
		len(tt) != 2 || tt[0].Name != "Festival" || tt[0].Left != 1000 {
		t.Errorf("acara 2 = %+v", got[0])
	}

	e, err := repo.Get(ctx, 3)
	if err != nil || e.Title != "Lokakarya Go untuk Pemula" ||
		e.OrganizerID != 1 || e.PosterKey != "" {
		t.Errorf("Get(3) = %+v, %v", e, err)
	}
	if err := repo.SetPoster(ctx, 3, "events/3/p.png"); err != nil {
		t.Fatal(err)
	}
	if e, _ = repo.Get(ctx, 3); e.PosterKey != "events/3/p.png" {
		t.Errorf("PosterKey = %q", e.PosterKey)
	}
	if err := repo.SetPoster(ctx, 99, "x"); !errors.Is(err,
		event.ErrNotFound) {
		t.Errorf("SetPoster(99): err = %v", err)
	}
	if e.Version != 2 {
		t.Errorf("SetPoster tidak menaikkan versi: %d", e.Version)
	}

	// Paging keyset: dua halaman berisi satu acara, lalu habis.
	f := event.ListFilter{Now: time.Now().AddDate(0, 0, 7), Limit: 2}
	page, err := repo.List(ctx, f)
	if err != nil || len(page) != 2 || page[0].ID != 1 {
		t.Fatalf("List halaman 1 = %+v, %v", page, err)
	}
	f.After = &event.Position{StartsAt: page[1].StartsAt, ID: page[1].ID}
	if page, _ = repo.List(ctx, f); len(page) != 1 || page[0].ID != 3 {
		t.Errorf("List halaman 2 = %+v", page)
	}
	// Wildcard LIKE di kata kunci dicari apa adanya.
	f = event.ListFilter{Now: time.Now(), Query: "%", Limit: 10}
	if page, _ = repo.List(ctx, f); len(page) != 0 {
		t.Errorf("cari %%: %d acara, seharusnya 0", len(page))
	}

	// Optimistic locking: versi 2 berhasil, versi 2 lagi ditolak.
	title := "Lokakarya Go Lanjutan"
	e, err = repo.Update(ctx, 3, 2, event.Patch{Title: &title})
	if err != nil || e.Title != title || e.Version != 3 ||
		e.Venue != "Lab Komputer 2" {
		t.Errorf("Update = %+v, %v", e, err)
	}
	_, err = repo.Update(ctx, 3, 2, event.Patch{Title: &title})
	if !errors.Is(err, event.ErrVersionMismatch) {
		t.Errorf("Update versi usang: err = %v", err)
	}
	if _, err := repo.Update(ctx, 99, 1, event.Patch{}); !errors.Is(err,
		event.ErrNotFound) {
		t.Errorf("Update(99): err = %v", err)
	}
	if _, err := repo.Get(ctx, 99); !errors.Is(err, event.ErrNotFound) {
		t.Errorf("Get(99): err = %v, seharusnya ErrNotFound", err)
	}
	// Acara tanpa jenis tiket: daftar kosong ([] di JSON), bukan nil.
	_, err = pool.Exec(ctx, `DELETE FROM ticket_types WHERE event_id = 3`)
	if err != nil {
		t.Fatal(err)
	}
	if e, _ := repo.Get(ctx, 3); e.TicketTypes == nil ||
		len(e.TicketTypes) != 0 {
		t.Errorf("TicketTypes = %#v", e.TicketTypes)
	}
}
