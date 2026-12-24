package event_test

import (
	"errors"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/event"
)

func TestSetInfo(t *testing.T) {
	pool := dbtest.New(t)
	if err := db.Seed(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	s := event.NewService(event.NewPostgresRepository(pool), time.Now)
	pending := func() (n int) {
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox
			WHERE key = 'event.changed'
			AND body = '{"event_id": 2}'`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := pending()
	e, err := s.SetInfo(t.Context(), 2, 1, []event.Info{
		{Question: " Ada musala? ", Answer: "Ada, di sisi timur."}})
	if err != nil || e.Version != 2 || pending() != before+1 {
		t.Fatal(e.Version, err, pending())
	}
	got, err := s.Info(t.Context(), 2)
	if err != nil || len(got) != 1 || got[0].Question != "Ada musala?" {
		t.Fatal(got, err)
	}
	// Versi basi: isi lama utuh dan tidak ada pesan baru.
	_, err = s.SetInfo(t.Context(), 2, 1, nil)
	if !errors.Is(err, event.ErrVersionMismatch) ||
		pending() != before+1 {
		t.Fatal(err)
	}
	var verr event.ValidationError
	_, err = s.SetInfo(t.Context(), 2, 2, []event.Info{{Question: "x"}})
	if !errors.As(err, &verr) {
		t.Fatal(err)
	}
}
