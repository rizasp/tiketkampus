package partner

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/pass"
	"tiketkampus/internal/service"
)

// Handler menjawab layanan notifikasi: apa isi surat ini, sekarang? Yang
// dikirim hanya yang dicetak di surat itu, bukan baris tabelnya. 404
// berarti suratnya tidak perlu dikirim lagi.
func Handler(db *pgxpool.Pool, token, baseURL string,
	key *pass.Signer, log *slog.Logger) http.Handler {
	c := content{db, baseURL, key}
	mux := http.NewServeMux()
	mux.Handle("GET /v1/etickets/{order}", answer(log, c.eticket))
	mux.Handle("GET /v1/reminders/{event}", answer(log, c.reminder))
	mux.Handle("GET /v1/newsletters/{consent}", answer(log, c.newsletter))
	return service.Partners(token, mux)
}

type content struct {
	db      *pgxpool.Pool
	baseURL string
	key     *pass.Signer // nil = e-tiket tanpa tanda tangan
}

// answer mengubah hasil get menjadi JSON, 404, atau 500.
func answer[T any](log *slog.Logger,
	get func(*http.Request) (T, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := get(r)
		switch {
		case errors.Is(err, pgx.ErrNoRows), errors.Is(err,
			strconv.ErrSyntax):
			http.Error(w, "tidak ada", http.StatusNotFound)
		case err != nil:
			log.ErrorContext(r.Context(), "permintaan layanan lain",
				"route", r.Pattern, "err", err)
			http.Error(w, "gagal", http.StatusInternalServerError)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			json.NewEncoder(w).Encode(v)
		}
	})
}

// Eticket adalah semua yang dicetak di e-tiket satu pesanan.
type Eticket struct {
	OrderID  int       `json:"order_id"`
	Event    string    `json:"event"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
	Type     string    `json:"type"`
	Name     string    `json:"name"`
	Email    string    `json:"email"`
	Codes    []string  `json:"codes"`
	Passes   []string  `json:"passes,omitempty"` // isi QR (Bab 26)
	URL      string    `json:"url"`
}

// eticket hanya menjawab untuk pesanan yang lunas saat ini.
func (c content) eticket(r *http.Request) (Eticket, error) {
	t := Eticket{URL: c.baseURL + "/app/tickets"}
	id, err := strconv.Atoi(r.PathValue("order"))
	if err != nil {
		return t, err
	}
	var eventID, typeID int
	err = c.db.QueryRow(r.Context(), `SELECT o.id, e.title, e.venue,
		e.starts_at, tt.name, u.name, u.email,
		(SELECT array_agg(t.code ORDER BY t.id) FROM tickets t
			WHERE t.order_id = o.id), e.id, tt.id
		FROM orders o
		JOIN ticket_types tt ON tt.id = o.ticket_type_id
		JOIN events e ON e.id = tt.event_id
		JOIN users u ON u.id = o.user_id
		WHERE o.id = $1 AND o.status = 'paid'`, id).
		Scan(&t.OrderID, &t.Event, &t.Venue, &t.StartsAt, &t.Type, &t.Name,
			&t.Email, &t.Codes, &eventID, &typeID)
	if err == nil && c.key != nil {
		t.Passes = c.key.SignAll(eventID, typeID, t.Codes)
	}
	return t, err
}

// Reminder adalah pengingat untuk satu browser.
type Reminder struct {
	EventID  int       `json:"event_id"`
	Event    string    `json:"event"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
	URL      string    `json:"url"`
	Endpoint string    `json:"endpoint"`
	P256dh   string    `json:"p256dh"`
	Auth     string    `json:"auth"`
	Lang     string    `json:"lang"`
}

func (c content) reminder(r *http.Request) (Reminder, error) {
	m := Reminder{URL: c.baseURL + "/app/tickets"}
	id, err := strconv.Atoi(r.PathValue("event"))
	if err != nil {
		return m, err
	}
	err = c.db.QueryRow(r.Context(), `SELECT e.id, e.title, e.venue,
		e.starts_at, p.endpoint, p.p256dh, p.auth, p.lang
		FROM events e, push_subscriptions p
		WHERE e.id = $1 AND p.endpoint = $2 AND e.starts_at > now()`,
		id, r.URL.Query().Get("endpoint")).
		Scan(&m.EventID, &m.Event, &m.Venue, &m.StartsAt, &m.Endpoint,
			&m.P256dh, &m.Auth, &m.Lang)
	return m, err
}

// Newsletter adalah kabar acara untuk satu orang.
type Newsletter struct {
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Events      []string `json:"events"`
	Unsubscribe string   `json:"unsubscribe"`
}

// newsletter menjawab 404 bila persetujuannya sudah ditarik, juga bila
// baru saja.
func (c content) newsletter(r *http.Request) (Newsletter, error) {
	id := r.PathValue("consent")
	n := Newsletter{Unsubscribe: c.baseURL + "/berhenti/" + id}
	err := c.db.QueryRow(r.Context(), `SELECT u.name, u.email
		FROM consents c JOIN users u ON u.id = c.user_id
		WHERE c.id::text = $1 AND c.withdrawn_at IS NULL`, id).
		Scan(&n.Name, &n.Email)
	if err != nil {
		return n, err
	}
	n.Events, err = c.upcoming(r.Context())
	return n, err
}

func (c content) upcoming(ctx context.Context) ([]string, error) {
	rows, _ := c.db.Query(ctx, `SELECT title || ' (' || venue || ')'
		|| E'\n' || $1 || '/events/' || id FROM events
		WHERE starts_at BETWEEN now() AND now() + interval '14 days'
		ORDER BY starts_at, id`, c.baseURL)
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
