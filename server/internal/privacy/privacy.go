package privacy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Notice adalah versi pemberitahuan privasi di /privasi. Naikkan setiap
// kali isinya berubah: persetujuan dicatat bersama versi yang dibaca.
const Notice = "2026-12-25"

var (
	ErrNotice     = errors.New("pemberitahuan privasi sudah berganti")
	ErrOwnsEvents = errors.New("akun masih memiliki acara")
	ErrNoConsent  = errors.New("persetujuan tidak ditemukan")
)

type Service struct {
	DB *pgxpool.Pool
}

// Consent adalah keadaan satu persetujuan. Tidak pernah menjawab sama
// dengan menolak.
type Consent struct {
	Purpose string     `json:"purpose"`
	Granted bool       `json:"granted"`
	Since   *time.Time `json:"since,omitempty"`
	Notice  string     `json:"notice"` // versi yang berlaku sekarang
}

func (s *Service) Newsletter(ctx context.Context, userID int) (Consent,
	error) {
	c := Consent{Purpose: "newsletter", Notice: Notice}
	err := s.DB.QueryRow(ctx, `SELECT granted_at FROM consents
		WHERE user_id = $1 AND purpose = $2 AND withdrawn_at IS NULL`,
		userID, c.Purpose).Scan(&c.Since)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, nil
	}
	c.Granted = err == nil
	return c, err
}

// SetNewsletter mencatat jawaban pengguna. notice adalah versi yang
// tampil di layarnya; versi lama ditolak, karena orang tidak dapat
// menyetujui kalimat yang tidak dibacanya.
func (s *Service) SetNewsletter(ctx context.Context, userID int,
	granted bool, notice string) (Consent, error) {
	var err error
	switch {
	case !granted:
		_, err = s.DB.Exec(ctx, `UPDATE consents SET withdrawn_at = now()
			WHERE user_id = $1 AND purpose = 'newsletter'
			AND withdrawn_at IS NULL`, userID)
	case notice != Notice:
		err = ErrNotice
	default:
		_, err = s.DB.Exec(ctx, `INSERT INTO consents (user_id, purpose,
			notice) VALUES ($1, 'newsletter', $2)
			ON CONFLICT (user_id, purpose) WHERE withdrawn_at IS NULL
			DO NOTHING`, userID, notice)
	}
	if err != nil {
		return Consent{}, err
	}
	return s.Newsletter(ctx, userID)
}

// Withdraw menarik persetujuan dari tautan di email, tanpa login. ID-nya
// acak 122 bit, jadi memilikinya berarti menerima emailnya.
func (s *Service) Withdraw(ctx context.Context, id string) error {
	tag, err := s.DB.Exec(ctx, `UPDATE consents
		SET withdrawn_at = coalesce(withdrawn_at, now())
		WHERE id::text = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNoConsent
	}
	return err
}

// Erase menghapus akun. Yang tersisa hanya angka penjualan: pesanan
// kehilangan pembelinya, dan kode tiketnya tetap berlaku di pintu masuk.
func (s *Service) Erase(ctx context.Context, userID int) error {
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Urutan kuncinya sama dengan pemesanan: orang, lalu jenis tiket.
		for _, sql := range []string{
			`SELECT FROM users WHERE id = $1 FOR UPDATE`,
			`SELECT FROM ticket_types WHERE id IN (SELECT ticket_type_id
				FROM orders WHERE user_id = $1 AND status = 'pending')
				ORDER BY id FOR UPDATE`,
			// Kursi yang belum dibayar dilepas sekarang juga.
			`WITH c AS (UPDATE orders SET status = 'cancelled'
				WHERE user_id = $1 AND status = 'pending'
				RETURNING ticket_type_id, quantity)
			UPDATE ticket_types t SET sold = t.sold - s.quantity
			FROM (SELECT ticket_type_id, sum(quantity) AS quantity
				FROM c GROUP BY 1) s WHERE t.id = s.ticket_type_id`,
			`UPDATE orders SET idempotency_key = NULL, request_hash = NULL
				WHERE user_id = $1`,
			`UPDATE assistant_answers SET question = '', answer = '',
				conversation_id = gen_random_uuid() WHERE user_id = $1`,
			`DELETE FROM outbox WHERE body->>'endpoint' IN (SELECT endpoint
				FROM push_subscriptions WHERE user_id = $1)`,
			`INSERT INTO erasures (user_id) VALUES ($1)
				ON CONFLICT DO NOTHING`,
			// Sisanya mengikuti ON DELETE di skema.
			`DELETE FROM users WHERE id = $1`,
		} {
			if _, err := tx.Exec(ctx, sql, userID); err != nil {
				return err
			}
		}
		return nil
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) &&
		pgErr.ConstraintName == "events_organizer_id_fkey" {
		return ErrOwnsEvents
	}
	return err
}

// EraseAgain membaca nomor akun, satu per baris, dan menghapus yang
// muncul kembali bersama cadangan yang dipulihkan.
func (s *Service) EraseAgain(ctx context.Context, r io.Reader) (int,
	error) {
	n := 0
	for sc := bufio.NewScanner(r); sc.Scan(); {
		id, err := strconv.Atoi(strings.TrimSpace(sc.Text()))
		if err != nil {
			return n, err
		}
		var back bool
		err = s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users
			WHERE id = $1)`, id).Scan(&back)
		if err == nil && back {
			err = s.Erase(ctx, id)
			n++
		}
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
