package main

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/observe"
	"tiketkampus/internal/outbox"
)

type store struct{ db *pgxpool.Pool }

// received adalah isi pesan "payment.received".
type received struct {
	PaymentID string `json:"payment_id"`
	OrderID   int    `json:"order_id"`
	Amount    int    `json:"amount"`
}

// Receive menyimpan uang yang masuk dan mengabarkannya, dalam satu
// transaksi. Kabar kembar dari gerbang tidak mengubah apa pun.
func (s *store) Receive(ctx context.Context, p received) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO payments (id, order_id,
			amount) VALUES ($1, $2, $3) ON CONFLICT (id) DO NOTHING`,
			p.PaymentID, p.OrderID, p.Amount)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		return outbox.Add(ctx, tx, "payment.received", p)
	})
}

// decided adalah isi pesan "payment.decided", jawaban aplikasi utama.
type decided struct {
	PaymentID string `json:"payment_id"`
	Accepted  bool   `json:"accepted"`
}

type refundDue struct {
	PaymentID string `json:"payment_id"`
}

// Decide mencatat jawaban yang pertama. Uang yang ditolak dijadwalkan
// untuk dikembalikan: itulah kompensasi saga ini.
func (s *store) Decide(ctx context.Context, d decided) error {
	return pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE payments SET decided_at = now(),
			status = CASE WHEN $2 THEN 'accepted' ELSE 'refused' END
			WHERE id = $1 AND status = 'received'`, d.PaymentID, d.Accepted)
		if err != nil || tag.RowsAffected() == 0 || d.Accepted {
			return err
		}
		return outbox.Add(ctx, tx, "refund.due", refundDue{d.PaymentID})
	})
}

// Refund meminta gerbang mengembalikan uangnya, lalu mencatatnya. Bila
// proses mati di antara keduanya, permintaan yang sama terkirim lagi;
// gerbang mengenalinya dari nomor pembayarannya.
func (s *store) Refund(ctx context.Context, d refundDue,
	send func(ctx context.Context, id string, amount int) error) error {
	var amount int
	err := s.db.QueryRow(ctx, `SELECT amount FROM payments
		WHERE id = $1 AND status = 'refused'`, d.PaymentID).Scan(&amount)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // sudah dikembalikan
	} else if err != nil {
		return err
	}
	if err := send(ctx, d.PaymentID, amount); err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE payments SET status = 'refunded',
		refunded_at = now() WHERE id = $1`, d.PaymentID)
	return err
}

// AskAgain mengulang pertanyaan yang belum dijawab sesudah lima menit.
// Aplikasi utama menjawab pertanyaan yang sama dengan jawaban yang sama.
func (s *store) AskAgain(ctx context.Context) (int, error) {
	var n int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE payments SET asked_at = now()
			WHERE status = 'received'
				AND asked_at < now() - interval '5 minutes'
			RETURNING id, order_id, amount`)
		late, err := pgx.CollectRows(rows, pgx.RowToStructByPos[received])
		if err != nil {
			return err
		}
		for _, p := range late {
			err := outbox.Add(ctx, tx, "payment.received", p)
			if err != nil {
				return err
			}
		}
		n = len(late)
		return nil
	})
	return n, err
}

// watch melaporkan uang yang nasibnya belum diputuskan.
func (s *store) watch(ctx context.Context) {
	observe.Gauge("bayar_undecided_oldest_seconds",
		"Umur uang tertua yang belum diterima atau ditolak.",
		func() float64 {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			var age float64
			err := s.db.QueryRow(ctx, `SELECT coalesce(extract(epoch FROM
				now() - min(received_at)), 0) FROM payments
				WHERE status = 'received'`).Scan(&age)
			if err != nil {
				return math.NaN()
			}
			return age
		})
}
