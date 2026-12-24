package order

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"tiketkampus/internal/outbox"
)

// PlaceCommand adalah isi pesan "order.place".
type PlaceCommand struct {
	RequestID string `json:"request_id"`
}

func (r *PostgresRepository) Queued(ctx context.Context,
	ticketTypeID int) (bool, error) {
	var queued bool
	err := r.db.QueryRow(ctx, `SELECT queued FROM ticket_types
		WHERE id = $1`, ticketTypeID).Scan(&queued)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrTicketTypeNotFound
	}
	return queued, err
}

func (r *PostgresRepository) Enqueue(ctx context.Context, userID int,
	in PlaceInput, key string) (Request, error) {
	var id string
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO order_requests (user_id,
			ticket_type_id, quantity, idempotency_key)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id, idempotency_key) DO NOTHING
			RETURNING id::text`, userID, in.TicketTypeID, in.Quantity, key).
			Scan(&id)
		if err == nil {
			return outbox.Add(ctx, tx, "order.place", PlaceCommand{id})
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Kunci ini sudah punya tempat: kembalikan tempat yang sama.
		var same bool
		err = tx.QueryRow(ctx, `SELECT id::text, ticket_type_id = $3
			AND quantity = $4 FROM order_requests
			WHERE user_id = $1 AND idempotency_key = $2`, userID, key,
			in.TicketTypeID, in.Quantity).Scan(&id, &same)
		if err == nil && !same {
			return ErrKeyReused
		}
		return err
	})
	if err != nil {
		return Request{}, err
	}
	return r.Request(ctx, id, userID)
}

func (r *PostgresRepository) Request(ctx context.Context, id string,
	userID int) (Request, error) {
	var uuid pgtype.UUID
	if uuid.Scan(id) != nil {
		return Request{}, ErrOrderNotFound
	}
	rows, _ := r.db.Query(ctx, `SELECT q.id::text, q.state,
		CASE WHEN q.state = 'queued' THEN (
			SELECT count(*) FROM order_requests a
			WHERE a.state = 'queued' AND a.seq <= q.seq
				AND a.ticket_type_id = q.ticket_type_id)
		ELSE 0 END, coalesce(q.order_id, 0), q.problem
		FROM order_requests q
		WHERE q.id = $1 AND q.user_id = $2`, uuid, userID)
	q, err := pgx.CollectExactlyOneRow(rows,
		pgx.RowToStructByPos[Request])
	if errors.Is(err, pgx.ErrNoRows) {
		return q, ErrOrderNotFound
	}
	return q, err
}

// reasons memetakan penolakan ke jenis masalah di API (Subbab 10.4).
var reasons = map[error]string{
	ErrSoldOut: "sold-out", ErrSalesClosed: "sales-closed",
	ErrPersonLimit:        "person-limit",
	ErrTicketTypeNotFound: "not-found", ErrKeyReused: "conflict",
}

// Serve melayani satu tempat di antrean. Place memakai kunci idempoten
// milik pengguna, sehingga pesan yang diantar dua kali tidak membuat
// dua pesanan. Kesalahan yang dikembalikan berarti "coba lagi nanti".
func (r *PostgresRepository) Serve(ctx context.Context,
	cmd PlaceCommand, now time.Time) error {
	var userID int
	var in PlaceInput
	var key string
	err := r.db.QueryRow(ctx, `SELECT user_id, ticket_type_id, quantity,
		idempotency_key FROM order_requests
		WHERE id = $1::uuid AND state = 'queued'`, cmd.RequestID).
		Scan(&userID, &in.TicketTypeID, &in.Quantity, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // sudah dilayani
	} else if err != nil {
		return err
	}
	o, err := r.Place(ctx, userID, in, key, now)
	state, problem := "succeeded", ""
	if err != nil {
		if problem = reasons[err]; problem == "" {
			return err
		}
		state = "failed"
	}
	_, err = r.db.Exec(ctx, `UPDATE order_requests SET state = $2,
		problem = $3, order_id = nullif($4, 0) WHERE id = $1::uuid`,
		cmd.RequestID, state, problem, o.ID)
	return err
}
