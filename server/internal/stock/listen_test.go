package stock_test

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/order"
	"tiketkampus/internal/stock"
)

// TestListen: pesanan dan pembatalan sampai ke penonton tanpa kode
// pemesanan mengenal paket stock sama sekali.
func TestListen(t *testing.T) {
	pool := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	repo := order.NewPostgresRepository(pool)
	h := stock.NewHub(repo.TicketTypes, slog.New(slog.DiscardHandler))
	go h.Run(ctx)
	stopped := make(chan struct{})
	go func() { stock.Listen(ctx, pool, h); close(stopped) }()
	defer func() { cancel(); <-stopped }()

	w, err := h.Watch(2) // acara 2: Festival 1000, VIP 50
	if err != nil {
		t.Fatal(err)
	}
	expect := func(want int) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case types := <-w.C:
				if types[1].Left == want {
					return
				}
			case <-deadline:
				t.Fatalf("sisa VIP %d tidak pernah sampai", want)
			}
		}
	}
	expect(50)
	o, err := repo.Place(ctx, 4, order.PlaceInput{TicketTypeID: 4,
		Quantity: 3}, "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	expect(47)
	if err := repo.Cancel(ctx, o.ID, 4); err != nil {
		t.Fatal(err)
	}
	expect(50)

	// Koneksi LISTEN diputus paksa, lalu kuota berubah selama putus.
	if _, err := pool.Exec(ctx, `SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity WHERE query = 'LISTEN ticket_stock'
		AND datname = current_database()`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE ticket_types SET sold = 10
		WHERE id = 4`); err != nil {
		t.Fatal(err)
	}
	expect(40)
}
