package outbox

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/db/dbtest"
)

func TestOutbox(t *testing.T) {
	ctx := t.Context()
	db := dbtest.New(t)
	if _, err := db.Exec(ctx, `CREATE TABLE loans (id int PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	lend := func(id int, after error) error {
		return pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `INSERT INTO loans VALUES ($1)`,
				id); err != nil {
				return err
			}
			if err := Add(ctx, tx, "buku.dipinjam",
				map[string]int{"loan_id": id}); err != nil {
				return err
			}
			return after
		})
	}
	var mu sync.Mutex
	var got []string
	broken := errors.New("broker mati")
	down := false
	publish := func(_ context.Context, msgs ...broker.Message) error {
		mu.Lock()
		defer mu.Unlock()
		for _, m := range msgs {
			got = append(got, string(m.Body))
		}
		if down {
			return broken // pengakuannya hilang di jalan
		}
		return nil
	}

	lend(1, nil)
	lend(2, errors.New("dibatalkan")) // pesannya ikut batal
	lend(3, nil)
	down = true
	if _, err := Relay(ctx, db, publish, 10); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
	down = false
	if n, err := Relay(ctx, db, publish, 10); n != 2 || err != nil {
		t.Errorf("%d terkirim, %v", n, err)
	}
	// Pesan 1 dan 3 dua kali, berurutan; pesan 2 tidak pernah ada.
	want := `[{"loan_id": 1} {"loan_id": 3} {"loan_id": 1} {"loan_id": 3}]`
	if fmt.Sprint(got) != want {
		t.Errorf("terkirim %v", got)
	}

	// Lima pengantar bersamaan tidak mengirim kembar.
	got = nil
	for i := range 40 {
		lend(10+i, nil)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			for range 20 {
				if _, err := Relay(ctx, db, publish, 7); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	if len(got) != 40 || got[0] != `{"loan_id": 10}` ||
		got[39] != `{"loan_id": 49}` {
		t.Errorf("%d pesan: %v", len(got), got)
	}
}
