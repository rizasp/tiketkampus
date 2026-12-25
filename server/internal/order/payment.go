package order

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/outbox"
)

// Paid adalah isi pesan "order.paid". Hanya ID: konsumen membaca
// keadaan terbaru sendiri, dan data pribadi tidak singgah di broker.
type Paid struct {
	OrderID int `json:"order_id"`
}

// Decided adalah jawaban kita kepada layanan pembayaran, isi pesan
// "payment.decided". Uang yang ditolak dikembalikan olehnya.
type Decided struct {
	PaymentID string `json:"payment_id"`
	OrderID   int    `json:"order_id"`
	Accepted  bool   `json:"accepted"`
}

// Pay memutuskan nasib uang yang sudah masuk. Pesanan yang masih menunggu
// dengan jumlah yang cocok menjadi lunas; selain itu uangnya ditolak.
// Keputusan, e-tiket, dan jawabannya tersimpan dalam satu transaksi.
// Kabar yang sama boleh datang berkali-kali: jawabannya tidak berubah.
func (r *PostgresRepository) Pay(ctx context.Context, p Payment) (
	accepted bool, err error) {
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var status string
		var quantity, total int
		err := tx.QueryRow(ctx, `SELECT status, quantity,
			quantity * unit_price FROM orders WHERE id = $1 FOR UPDATE`,
			p.OrderID).Scan(&status, &quantity, &total)
		if errors.Is(err, pgx.ErrNoRows) { // uangnya tetap harus kembali
			accepted = false
			return r.answer(ctx, tx, p, false)
		} else if err != nil {
			return err
		}
		accepted = status == "pending" && p.Amount == total
		// Kabar kembar: pakai keputusan yang dulu.
		var first bool
		err = tx.QueryRow(ctx, `WITH baru AS (
				INSERT INTO payments (id, order_id, amount, status)
				VALUES ($1, $2, $3,
					CASE WHEN $4 THEN 'accepted' ELSE 'refund' END)
				ON CONFLICT (id) DO NOTHING RETURNING status)
			SELECT true, status = 'accepted' FROM baru UNION ALL
			SELECT false, status = 'accepted' FROM payments WHERE id = $1`,
			p.ID, p.OrderID, p.Amount, accepted).Scan(&first, &accepted)
		if err == nil && first && accepted {
			_, err = settle(ctx, tx, p.OrderID, quantity)
		}
		if err != nil {
			return err
		}
		return r.answer(ctx, tx, p, accepted)
	})
	return accepted, err
}

func (r *PostgresRepository) answer(ctx context.Context, tx pgx.Tx,
	p Payment, accepted bool) error {
	return outbox.Add(ctx, tx, "payment.decided", Decided{PaymentID: p.ID,
		OrderID: p.OrderID, Accepted: accepted})
}

// Extend memberi waktu baru, dihitung dari sekarang. Waktu yang masih
// lebih panjang tidak pernah dipotong.
func (r *PostgresRepository) Extend(ctx context.Context, orderID,
	userID int) (Order, error) {
	tag, err := r.db.Exec(ctx, `UPDATE orders
		SET expires_at = greatest(expires_at, now() + $3),
			extensions = extensions + 1
		WHERE id = $1 AND user_id = $2 AND status = 'pending'
			AND expires_at > now() AND extensions < $4`,
		orderID, userID, Extension, MaxExtensions)
	if err != nil {
		return Order{}, err
	}
	if tag.RowsAffected() == 0 {
		return Order{}, r.unchanged(ctx, orderID, userID, ErrNotExtendable)
	}
	return r.Get(ctx, orderID, userID)
}

// Expire melepas pesanan yang lewat batas waktunya, paling banyak
// limit sekali jalan. Aman dijalankan beberapa proses sekaligus: SKIP
// LOCKED melewati baris yang sedang dikerjakan atau sedang dibayar.
func (r *PostgresRepository) Expire(ctx context.Context,
	limit int) (int, error) {
	var n int
	err := r.db.QueryRow(ctx, `WITH due AS (
			SELECT id FROM orders
			WHERE status = 'pending' AND expires_at < now() - $1::interval
			ORDER BY expires_at LIMIT $2 FOR UPDATE SKIP LOCKED),
		expired AS (
			UPDATE orders SET status = 'expired' FROM due
			WHERE orders.id = due.id
			RETURNING ticket_type_id, quantity),
		released AS (
			UPDATE ticket_types t SET sold = t.sold - e.quantity
			FROM (SELECT ticket_type_id, sum(quantity) AS quantity
				FROM expired GROUP BY 1) e
			WHERE t.id = e.ticket_type_id)
		SELECT count(*) FROM expired`, Grace, limit).Scan(&n)
	return n, err
}
