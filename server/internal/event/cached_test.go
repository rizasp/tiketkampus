package event

import (
	"testing"
	"time"

	"tiketkampus/internal/cache"
	"tiketkampus/internal/testenv"
)

func TestCached(t *testing.T) {
	ctx := t.Context()
	r, err := cache.Open(testenv.Start(t, testenv.Redis))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	now := time.Now()
	source := NewMemoryRepository([]Event{{ID: 9001, Title: "Lama",
		StartsAt: now.Add(time.Hour), PosterKey: "p.png",
		TicketTypes: []TicketType{{ID: 1, Name: "Umum", Left: 5}}}})
	c := NewCached(source, r)
	s := NewService(c, func() time.Time { return now })
	c.one.Drop(ctx, "9001")
	c.list.Drop(ctx, "21")

	for range 2 { // pertama dari sumber, kedua dari Redis
		e, err := s.Get(ctx, 9001)
		if err != nil || e.PosterKey != "p.png" || e.Version != 1 ||
			len(e.TicketTypes) != 1 || e.TicketTypes[0].Left != 5 {
			t.Fatalf("%+v, %v", e, err)
		}
		list, _, err := s.List(ctx, "", nil, 20)
		if err != nil || len(list) != 1 || list[0].PosterKey != "p.png" {
			t.Fatalf("daftar %+v, %v", list, err)
		}
	}

	// Diubah di belakang punggung cache: Get masih lama, Fresh tidak.
	title := "Baru"
	if _, err := source.Update(ctx, 9001, 1,
		Patch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Get(ctx, 9001); e.Title != "Lama" {
		t.Errorf("Get = %q", e.Title)
	}
	if e, _ := s.Fresh(ctx, 9001); e.Title != title || e.Version != 2 {
		t.Errorf("Fresh = %+v", e)
	}
	// Diubah lewat cache: langsung terlihat.
	title = "Lebih baru"
	if _, err := s.Update(ctx, 9001, 2, Patch{Title: &title}); err != nil {
		t.Fatal(err)
	}
	if e, _ := s.Get(ctx, 9001); e.Title != title {
		t.Errorf("sesudah Update = %q", e.Title)
	}
	if _, err := s.Get(ctx, 9002); err != ErrNotFound {
		t.Errorf("err = %v", err)
	}
}
