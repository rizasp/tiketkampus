package event

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/outbox"
)

// PostgresRepository menyimpan acara di tabel events.
type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

// Urutan kolom di SELECT harus sama dengan urutan field Event.
const eventColumns = `id, title, venue, starts_at, description,
	category,
	(SELECT coalesce(json_agg(json_build_object('id', t.id,
			'name', t.name, 'price', t.price, 'remaining', t.quota - t.sold)
			ORDER BY t.price, t.id), '[]')
		FROM ticket_types t WHERE t.event_id = events.id),
	organizer_id, coalesce(poster_key, ''), version`

// likeEscaper membuat %, _, dan \ di kata kunci dicari apa adanya,
// bukan dibaca sebagai wildcard pola LIKE.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// List memakai paging keyset: syarat (starts_at, id) > (posisi
// terakhir) memanfaatkan indeks events_starts_at_id_idx, sehingga
// halaman ke-1000 secepat halaman pertama, tidak seperti OFFSET.
func (r *PostgresRepository) List(ctx context.Context,
	f ListFilter) ([]Event, error) {
	after := Position{StartsAt: f.Now} // halaman pertama
	if f.After != nil && f.After.StartsAt.After(f.Now) {
		after = *f.After
	}
	pattern := "%" + likeEscaper.Replace(f.Query) + "%"
	rows, _ := r.db.Query(ctx, `SELECT `+eventColumns+` FROM events
		WHERE (starts_at, id) > ($1, $2) AND title ILIKE $3
		ORDER BY starts_at, id LIMIT $4`,
		after.StartsAt, after.ID, pattern, f.Limit)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Event])
}

func (r *PostgresRepository) Get(ctx context.Context,
	id int) (Event, error) {
	rows, _ := r.db.Query(ctx,
		`SELECT `+eventColumns+` FROM events WHERE id = $1`, id)
	e, err := pgx.CollectOneRow(rows, pgx.RowToStructByPos[Event])
	if errors.Is(err, pgx.ErrNoRows) {
		return Event{}, ErrNotFound
	}
	return e, err
}

// Changed adalah isi pesan "event.changed": teks acara berubah, jadi
// indeks pencarian asisten perlu dihitung ulang (Subbab 16.10).
type Changed struct {
	EventID int `json:"event_id"`
}

func (r *PostgresRepository) Update(ctx context.Context, id,
	version int, p Patch) (Event, error) {
	return r.change(ctx, id, version, p, nil)
}

func (r *PostgresRepository) SetInfo(ctx context.Context, id,
	version int, items []Info) (Event, error) {
	return r.change(ctx, id, version, Patch{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM event_info
			WHERE event_id = $1`, id)
		for i, x := range items {
			if err == nil {
				_, err = tx.Exec(ctx, `INSERT INTO event_info
					(event_id, position, question, answer)
					VALUES ($1, $2, $3, $4)`, id, i, x.Question, x.Answer)
			}
		}
		return err
	})
}

func (r *PostgresRepository) Info(ctx context.Context, id int) ([]Info,
	error) {
	rows, _ := r.db.Query(ctx, `SELECT question, answer FROM event_info
		WHERE event_id = $1 ORDER BY position`, id)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Info])
}

// change adalah optimistic locking: syarat version = $2 dan kenaikan
// version terjadi atomik di baris yang sama. coalesce mempertahankan
// nilai lama untuk field yang tidak dikirim. Pesan untuk worker ikut di
// transaksi yang sama.
func (r *PostgresRepository) change(ctx context.Context, id,
	version int, p Patch, also func(pgx.Tx) error) (Event, error) {
	var e Event
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `UPDATE events SET
				title = coalesce($3, title),
				venue = coalesce($4, venue),
				starts_at = coalesce($5, starts_at),
				description = coalesce($6, description),
				version = version + 1
			WHERE id = $1 AND version = $2
			RETURNING `+eventColumns,
			id, version, p.Title, p.Venue, p.StartsAt, p.Description)
		var err error
		e, err = pgx.CollectOneRow(rows, pgx.RowToStructByPos[Event])
		if err == nil && also != nil {
			err = also(tx)
		}
		if err != nil {
			return err
		}
		return outbox.Add(ctx, tx, "event.changed", Changed{id})
	})
	if !errors.Is(err, pgx.ErrNoRows) {
		return e, err
	}
	// Tidak ada baris yang berubah: acaranya tidak ada, atau ada
	// tetapi versinya sudah berbeda.
	if _, err := r.Get(ctx, id); err != nil {
		return Event{}, err
	}
	return Event{}, ErrVersionMismatch
}

func (r *PostgresRepository) SetPoster(ctx context.Context, id int,
	key string) error {
	tag, err := r.db.Exec(ctx, `UPDATE events SET poster_key = $2,
		version = version + 1 WHERE id = $1`, id, key)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}
