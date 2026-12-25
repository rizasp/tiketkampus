package push

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/outbox"
)

// Ahead adalah jarak pengingat dari waktu mulai acara.
const Ahead = 24 * time.Hour

type Service struct {
	db  *pgxpool.Pool
	key string
	now func() time.Time
}

func NewService(db *pgxpool.Pool, publicKey string,
	now func() time.Time) *Service {
	return &Service{db: db, key: publicKey, now: now}
}

// PublicKey dibutuhkan browser saat berlangganan. Pasangannya hanya
// dimiliki layanan notifikasi.
func (s *Service) PublicKey() string { return s.key }

// Subscribe menyimpan langganan milik userID. Browser yang dipakai
// bergantian selalu menjadi milik pengguna yang terakhir memintanya.
func (s *Service) Subscribe(ctx context.Context, userID int,
	sub Subscription) error {
	if !allowed(sub.Endpoint) || sub.Keys.P256dh == "" ||
		sub.Keys.Auth == "" || sub.Lang != "id" && sub.Lang != "en" {
		return ErrInvalid
	}
	_, err := s.db.Exec(ctx, `INSERT INTO push_subscriptions
		(endpoint, user_id, p256dh, auth, lang)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (endpoint) DO UPDATE SET user_id = excluded.user_id,
			p256dh = excluded.p256dh, auth = excluded.auth,
			lang = excluded.lang`,
		sub.Endpoint, userID, sub.Keys.P256dh, sub.Keys.Auth, sub.Lang)
	return err
}

func (s *Service) Unsubscribe(ctx context.Context, userID int,
	endpoint string) error {
	_, err := s.db.Exec(ctx, `DELETE FROM push_subscriptions
		WHERE endpoint = $1 AND user_id = $2`, endpoint, userID)
	return err
}

// Due adalah isi pesan "reminder.due": satu browser untuk satu acara.
type Due struct {
	EventID  int    `json:"event_id"`
	Endpoint string `json:"endpoint"`
}

// Remind mencatat pengingat yang sudah waktunya dan menitipkannya ke
// outbox dalam transaksi yang sama. Tidak ada yang hilang bila proses
// ini mati, dan tabel reminders mencegah acara yang sama dicatat lagi.
func (s *Service) Remind(ctx context.Context) (int, error) {
	var n int
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		now := s.now()
		rows, _ := tx.Query(ctx, `WITH due AS (
			INSERT INTO reminders (user_id, event_id)
			SELECT DISTINCT o.user_id, e.id
			FROM events e
			JOIN ticket_types t ON t.event_id = e.id
			JOIN orders o ON o.ticket_type_id = t.id
			JOIN push_subscriptions p ON p.user_id = o.user_id
			WHERE e.starts_at > $1 AND e.starts_at <= $2
				AND o.status = 'paid'
			ON CONFLICT DO NOTHING
			RETURNING user_id, event_id)
			SELECT due.event_id, p.endpoint FROM due
			JOIN push_subscriptions p ON p.user_id = due.user_id`,
			now, now.Add(Ahead))
		due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Due])
		if err != nil {
			return err
		}
		for _, d := range due {
			err := outbox.Add(ctx, tx, "reminder.due", d)
			if err != nil {
				return err
			}
		}
		n = len(due)
		return nil
	})
	return n, err
}

// Gone adalah isi pesan "subscription.gone" dari layanan notifikasi.
type Gone struct {
	Endpoint string `json:"endpoint"`
}

// Forget menghapus langganan yang izinnya sudah dicabut di browser.
func Forget(ctx context.Context, db *pgxpool.Pool, g Gone) error {
	_, err := db.Exec(ctx, `DELETE FROM push_subscriptions
		WHERE endpoint = $1`, g.Endpoint)
	return err
}
