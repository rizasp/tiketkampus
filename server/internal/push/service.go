package push

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/outbound"
	"tiketkampus/internal/outbox"
)

// Ahead adalah jarak pengingat dari waktu mulai acara.
const Ahead = 24 * time.Hour

type Service struct {
	db      *pgxpool.Pool
	cfg     Config
	baseURL string // alamat publik aplikasi, tanpa / di akhir
	now     func() time.Time
	client  *http.Client
}

func NewService(db *pgxpool.Pool, cfg Config, baseURL string,
	now func() time.Time) *Service {
	return &Service{db: db, cfg: cfg, baseURL: baseURL, now: now,
		client: outbound.NewClient(10 * time.Second)}
}

// PublicKey dibutuhkan browser saat berlangganan.
func (s *Service) PublicKey() string { return s.cfg.PublicKey }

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

type reminder struct {
	EventID  int
	Title    string
	Venue    string
	StartsAt time.Time
	Sub      Subscription
}

// Send mengirim satu pengingat. Bila pesannya diantar dua kali, Topic
// dan tag membuat pengingat kedua menggantikan yang pertama.
func (s *Service) Send(ctx context.Context, d Due) error {
	now := s.now()
	rows, _ := s.db.Query(ctx, `SELECT e.id, e.title, e.venue,
		e.starts_at, p.endpoint, p.p256dh, p.auth, p.lang
		FROM events e, push_subscriptions p
		WHERE e.id = $1 AND p.endpoint = $2 AND e.starts_at > $3`,
		d.EventID, d.Endpoint, now)
	r, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (
		r reminder, err error) {
		err = row.Scan(&r.EventID, &r.Title, &r.Venue, &r.StartsAt,
			&r.Sub.Endpoint, &r.Sub.Keys.P256dh, &r.Sub.Keys.Auth,
			&r.Sub.Lang)
		return r, err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // langganan dicabut atau acaranya sudah mulai
	} else if err != nil {
		return err
	}
	err = s.send(ctx, r.Sub, fmt.Sprintf("acara-%d", r.EventID),
		r.StartsAt.Sub(now), s.message(r))
	if errors.Is(err, errGone) { // izin dicabut di browser
		_, err = s.db.Exec(ctx, `DELETE FROM push_subscriptions
			WHERE endpoint = $1`, d.Endpoint)
	}
	return err
}

var wib = time.FixedZone("WIB", 7*60*60)

// Isi pengingat: acaranya besok atau hari ini, menurut WIB.
var texts = map[string]struct{ tomorrow, today, clock string }{
	"id": {"Besok pukul %s WIB di %s.", "Hari ini pukul %s WIB di %s.",
		"15.04"},
	"en": {"Tomorrow at %s WIB, %s.", "Today at %s WIB, %s.", "15:04"},
}

// message memakai format Declarative Web Push; browser yang belum
// mengenalnya menyerahkan JSON yang sama kepada service worker.
// Notifikasi tampil di layar terkunci: kode tiket tidak disertakan.
func (s *Service) message(r reminder) map[string]any {
	starts, text := r.StartsAt.In(wib), texts[r.Sub.Lang]
	format := text.tomorrow
	if starts.YearDay() == s.now().In(wib).YearDay() {
		format = text.today
	}
	return map[string]any{
		"web_push": 8030,
		"notification": map[string]any{
			"title": r.Title,
			"body": fmt.Sprintf(format, starts.Format(text.clock),
				r.Venue),
			"lang":     r.Sub.Lang,
			"tag":      fmt.Sprintf("acara-%d", r.EventID),
			"navigate": s.baseURL + "/app/tickets",
		},
	}
}
