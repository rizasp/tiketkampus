package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/event"
)

// Embed mengubah teks menjadi vektor; dipenuhi llm.Client.Embed.
type Embed func(context.Context, ...string) ([][]float32, error)

// Store mencari acara dan informasinya. Embedder adalah nama modelnya:
// vektor dari dua model berbeda tidak dapat dibandingkan.
type Store struct {
	DB       *pgxpool.Pool
	Embed    Embed
	Embedder string
}

// Awalan ini diminta embeddinggemma; model lain punya aturan sendiri.
const (
	queryPrefix   = "task: search result | query: "
	passageFormat = "title: %s | text: %s"
)

func (s *Store) vector(ctx context.Context, q string) (string, error) {
	v, err := s.Embed(ctx, queryPrefix+q)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(v[0])
	return string(b), err
}

// Filter mempersempit pencarian acara. Nilai kosong = tidak disaring.
type Filter struct {
	Query         string
	From, To      time.Time
	MaxPrice      *int
	AvailableOnly bool
}

// Found adalah acara seperti yang dilihat model dan kartu hasil.
type Found struct {
	ID          int                `json:"id"`
	Title       string             `json:"title"`
	Category    string             `json:"category"`
	Venue       string             `json:"venue"`
	StartsAt    time.Time          `json:"starts_at"`
	Description string             `json:"description"`
	TicketTypes []event.TicketType `json:"ticket_types"`
}

const foundColumns = `e.id, e.title, e.category, e.venue, e.starts_at,
	e.description, (SELECT coalesce(json_agg(json_build_object(
			'id', t.id, 'name', t.name, 'price', t.price,
			'left', t.quota - t.sold) ORDER BY t.price, t.id), '[]')
		FROM ticket_types t WHERE t.event_id = e.id)`

// Events menyaring dengan SQL, lalu mengurutkan menurut kemiripan
// makna. Tanpa Query, urutannya menurut waktu.
func (s *Store) Events(ctx context.Context, f Filter,
	limit int) ([]Found, error) {
	var vector *string // NULL: jaraknya NULL, urutannya menurut waktu
	if f.Query != "" {
		v, err := s.vector(ctx, f.Query)
		if err != nil {
			return nil, err
		}
		vector = &v
	}
	rows, _ := s.DB.Query(ctx, `SELECT `+foundColumns+` FROM events e
		WHERE e.starts_at >= $1 AND e.starts_at < $2
			AND (($3::integer IS NULL AND NOT $4) OR EXISTS (
				SELECT FROM ticket_types t WHERE t.event_id = e.id
				AND ($3 IS NULL OR t.price <= $3)
				AND (NOT $4 OR t.quota > t.sold)))
		ORDER BY (SELECT min(p.embedding <=> $5::vector)
				FROM event_passages p
				WHERE p.event_id = e.id AND p.model = $6),
			e.starts_at, e.id
		LIMIT $7`, f.From, f.To, f.MaxPrice, f.AvailableOnly, vector,
		s.Embedder, limit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Found])
}

// Passage adalah satu potongan informasi beserta acaranya.
type Passage struct {
	EventID    int    `json:"event_id"`
	EventTitle string `json:"event_title"`
	Title      string `json:"title"`
	Body       string `json:"text"`
}

// Info mencari potongan yang maknanya paling dekat. eventID 0 berarti
// di semua acara yang akan datang.
func (s *Store) Info(ctx context.Context, eventID int, q string,
	now time.Time, limit int) ([]Passage, error) {
	v, err := s.vector(ctx, q)
	if err != nil {
		return nil, err
	}
	rows, _ := s.DB.Query(ctx, `SELECT e.id, e.title, p.title, p.body
		FROM event_passages p JOIN events e ON e.id = p.event_id
		WHERE p.model = $1 AND (e.id = $2 OR $2 = 0 AND e.starts_at > $3)
		ORDER BY p.embedding <=> $4::vector LIMIT $5`,
		s.Embedder, eventID, now, v, limit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Passage])
}

// Words adalah pencarian kata biasa. Dipakai saat model tidak dapat
// dipakai, jadi tidak boleh membutuhkan embedding.
func (s *Store) Words(ctx context.Context, q string, now time.Time,
	limit int) ([]Found, error) {
	rows, _ := s.DB.Query(ctx, `WITH q AS (SELECT replace(
			plainto_tsquery('indonesian', $1)::text, ' & ', ' | ')::tsquery
			AS words),
		docs AS (SELECT id, to_tsvector('indonesian', concat_ws(' ',
				title, category, venue, description, (SELECT
					string_agg(question || ' ' || answer, ' ')
					FROM event_info WHERE event_id = events.id))) AS doc
			FROM events WHERE starts_at > $2)
		SELECT `+foundColumns+` FROM events e JOIN docs USING (id), q
		WHERE doc @@ words
		ORDER BY ts_rank(doc, words) DESC, e.starts_at LIMIT $3`,
		q, now, limit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Found])
}

// Offer adalah satu jenis tiket yang dapat ditawarkan sebagai kartu.
type Offer struct {
	EventID      int    `json:"event_id"`
	EventTitle   string `json:"event_title"`
	TicketTypeID int    `json:"ticket_type_id"`
	Name         string `json:"name"`
	Price        int    `json:"price"`
	Left         int    `json:"left"`
	Quantity     int    `json:"quantity"`
}

var errNoOffer = errors.New("jenis tiket tidak dijual")

func (s *Store) Offer(ctx context.Context, typeID int,
	now time.Time) (Offer, error) {
	var o Offer
	err := s.DB.QueryRow(ctx, `SELECT e.id, e.title, t.id, t.name,
			t.price, t.quota - t.sold
		FROM ticket_types t JOIN events e ON e.id = t.event_id
		WHERE t.id = $1 AND e.starts_at > $2`, typeID, now).Scan(
		&o.EventID, &o.EventTitle, &o.TicketTypeID, &o.Name, &o.Price,
		&o.Left)
	if errors.Is(err, pgx.ErrNoRows) {
		return o, errNoOffer
	}
	return o, err
}
