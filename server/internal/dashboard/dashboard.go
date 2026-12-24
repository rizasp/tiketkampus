// Package dashboard membaca data ringkasan untuk dasbor penyelenggara.
// Setiap method menerima sekumpulan ID sekaligus (batch), sehingga
// resolver GraphQL dapat menghindari masalah N+1 (Subbab 10.9).
package dashboard

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID       int
	Title    string
	Venue    string
	StartsAt time.Time
}

type TicketType struct {
	ID      int
	EventID int
	Name    string
	Price   int
	Quota   int
	Sold    int // kursi dialokasikan (pending + paid), Bab 8
}

// Sales merangkum pesanan satu jenis tiket.
type Sales struct {
	TicketTypeID   int
	PaidTickets    int
	PendingTickets int
	Revenue        int // rupiah, hanya dari pesanan paid
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// Events mengembalikan acara milik organizerID, terbaru dulu.
// organizerID 0 berarti semua acara (untuk admin).
func (r *Repository) Events(ctx context.Context, organizerID,
	limit int) ([]Event, error) {
	rows, _ := r.db.Query(ctx, `SELECT id, title, venue, starts_at
		FROM events WHERE $1 = 0 OR organizer_id = $1
		ORDER BY starts_at DESC, id DESC LIMIT $2`, organizerID, limit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

// TicketTypes mengembalikan jenis tiket untuk semua eventIDs dalam
// satu query, dikelompokkan per acara.
func (r *Repository) TicketTypes(ctx context.Context,
	eventIDs []int) (map[int][]TicketType, error) {
	rows, _ := r.db.Query(ctx, `SELECT id, event_id, name, price, quota,
		sold FROM ticket_types WHERE event_id = ANY($1)
		ORDER BY price, id`, eventIDs)
	types, err := pgx.CollectRows(rows, pgx.RowToStructByPos[TicketType])
	if err != nil {
		return nil, err
	}
	out := make(map[int][]TicketType, len(eventIDs))
	for _, id := range eventIDs {
		out[id] = []TicketType{} // acara tanpa jenis tiket: daftar kosong
	}
	for _, t := range types {
		out[t.EventID] = append(out[t.EventID], t)
	}
	return out, nil
}

// Sales merangkum pesanan untuk semua typeIDs dalam satu query.
func (r *Repository) Sales(ctx context.Context,
	typeIDs []int) (map[int]Sales, error) {
	rows, _ := r.db.Query(ctx, `SELECT t.id,
		coalesce(sum(o.quantity) FILTER (WHERE o.status = 'paid'), 0),
		coalesce(sum(o.quantity) FILTER (WHERE o.status = 'pending'), 0),
		coalesce(sum(o.quantity * o.unit_price)
			FILTER (WHERE o.status = 'paid'), 0)
		FROM unnest($1::bigint[]) AS t(id)
		LEFT JOIN orders o ON o.ticket_type_id = t.id
		GROUP BY t.id`, typeIDs)
	sales, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Sales])
	if err != nil {
		return nil, err
	}
	out := make(map[int]Sales, len(sales))
	for _, s := range sales {
		out[s.TicketTypeID] = s
	}
	return out, nil
}
