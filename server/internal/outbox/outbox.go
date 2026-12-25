// Package outbox menyimpan pesan di transaksi yang sama dengan
// datanya, lalu menyerahkannya ke broker sesudahnya (Subbab 15.7).
package outbox

import (
	"context"
	"encoding/json"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/observe"
)

// Add hanya menerima transaksi: pesan tidak dapat lahir tanpa datanya.
func Add(ctx context.Context, tx pgx.Tx, key string, data any) error {
	body, err := json.Marshal(data)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO outbox (key, body, trace)
		VALUES ($1, $2, nullif($3, ''))`, key, body, observe.Carry(ctx))
	return err
}

type Publish func(context.Context, ...broker.Message) error

const batch = 200

// Run mengantar pesan sampai ctx selesai atau broker tidak menjawab.
func Run(ctx context.Context, db *pgxpool.Pool, publish Publish) error {
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	clean := time.NewTicker(time.Hour)
	defer clean.Stop()
	for {
		n, err := Relay(ctx, db, publish, batch)
		if err != nil {
			return err
		}
		if n == batch {
			continue // masih ada: jangan menunggu
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clean.C:
			_, err := db.Exec(ctx, `DELETE FROM outbox
				WHERE sent_at < now() - interval '7 days'`)
			if err != nil {
				return err
			}
		case <-tick.C:
		}
	}
}

// Backlog melaporkan pesan yang belum terkirim dan umur yang tertua.
func Backlog(ctx context.Context, db *pgxpool.Pool) (n int, oldest float64,
	err error) {
	err = db.QueryRow(ctx, `SELECT count(*), coalesce(extract(epoch FROM
		now() - min(created_at)), 0) FROM outbox WHERE sent_at IS NULL`).
		Scan(&n, &oldest)
	return n, oldest, err
}

// Watch melaporkan umur pesan tertua kepada Prometheus.
func Watch(ctx context.Context, db *pgxpool.Pool) {
	observe.Gauge("tiket_outbox_oldest_seconds",
		"Umur pesan tertua yang belum sampai ke broker.",
		func() float64 {
			ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			_, oldest, err := Backlog(ctx, db)
			if err != nil {
				return math.NaN() // tidak tahu berbeda dengan nol
			}
			return oldest
		})
}

// Relay menyerahkan paling banyak limit pesan dan mengembalikan
// jumlahnya. Bila proses mati setelah publish tetapi sebelum COMMIT,
// pesan yang sama dikirim lagi: paling sedikit sekali.
func Relay(ctx context.Context, db *pgxpool.Pool, publish Publish,
	limit int) (int, error) {
	var msgs []broker.Message
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		// Kunci penasihat menjaga satu pengantar pada satu waktu,
		// sehingga urutan pesannya tidak tertukar.
		var mine bool
		err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(1515)`).
			Scan(&mine)
		if err != nil || !mine {
			return err
		}
		rows, _ := tx.Query(ctx, `SELECT id, message_id::text, key, body,
			coalesce(trace, '') FROM outbox WHERE sent_at IS NULL
			ORDER BY id LIMIT $1`, limit)
		var ids []int64
		var id int64
		var m broker.Message
		_, err = pgx.ForEachRow(rows, []any{&id, &m.ID, &m.Key, &m.Body,
			&m.Trace}, func() error {
			ids, msgs = append(ids, id), append(msgs, m)
			m.Body = nil // baris berikutnya memakai memori baru
			return nil
		})
		if err != nil || len(msgs) == 0 {
			return err
		}
		if err := publish(ctx, msgs...); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE outbox SET sent_at = now()
			WHERE id = ANY($1)`, ids)
		return err
	})
	if err != nil {
		return 0, err
	}
	return len(msgs), nil
}
