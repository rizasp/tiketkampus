package dashboard_test

import (
	"context"
	"testing"

	"tiketkampus/internal/dashboard"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
)

func TestRepository(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// Rina (4) memesan 2 VIP lunas dan 1 Festival pending.
	_, err := pool.Exec(ctx, `INSERT INTO orders (user_id,
		ticket_type_id, quantity, unit_price, status) VALUES
		(4, 4, 2, 250000, 'paid'), (4, 3, 1, 75000, 'pending')`)
	if err != nil {
		t.Fatal(err)
	}
	repo := dashboard.NewRepository(pool)
	events, err := repo.Events(ctx, 2, 10) // UKM Musik
	if err != nil || len(events) != 3 || events[0].ID != 2 {
		t.Fatalf("acara UKM = %+v, %v", events, err)
	}
	if all, _ := repo.Events(ctx, 0, 10); len(all) != 7 {
		t.Errorf("admin melihat %d acara, seharusnya 7", len(all))
	}
	types, err := repo.TicketTypes(ctx, []int{1, 2, 99})
	if err != nil || len(types[1]) != 2 || len(types[2]) != 2 ||
		types[99] == nil || len(types[99]) != 0 {
		t.Errorf("jenis tiket = %+v, %v", types, err)
	}
	sales, err := repo.Sales(ctx, []int{3, 4, 5})
	if err != nil || sales[4].PaidTickets != 2 ||
		sales[4].Revenue != 500000 || sales[3].PendingTickets != 1 ||
		sales[3].Revenue != 0 || sales[5] != (dashboard.Sales{
		TicketTypeID: 5}) {
		t.Errorf("penjualan = %+v, %v", sales, err)
	}
}
