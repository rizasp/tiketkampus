package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Index menghitung ulang semua potongan sebuah acara. Aman dijalankan
// berulang kali: isi lama diganti dalam satu transaksi.
func (s *Store) Index(ctx context.Context, eventID int) error {
	rows, _ := s.DB.Query(ctx, `SELECT version, title,
			title || '. ' || category, venue || '. ' || description
		FROM events WHERE id = $1
		UNION ALL
		SELECT e.version, e.title, i.question, i.answer
		FROM event_info i JOIN events e ON e.id = i.event_id
		WHERE e.id = $1`, eventID)
	type passage struct {
		Version            int
		Event, Title, Body string
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[passage])
	if err != nil || len(list) == 0 { // acaranya sudah dihapus
		return err
	}
	texts := make([]string, len(list))
	for i, p := range list {
		// Judul acara ikut dihitung: "Boleh bawa minum?" saja sama
		// untuk semua acara.
		texts[i] = fmt.Sprintf(passageFormat, p.Event+": "+p.Title, p.Body)
	}
	vectors, err := s.Embed(ctx, texts...)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Bila acaranya berubah selama vektor dihitung, hasil ini sudah
		// basi. Perubahan itu mengirim pesannya sendiri: berhenti saja.
		var version int
		err := tx.QueryRow(ctx, `SELECT version FROM events
			WHERE id = $1 FOR UPDATE`, eventID).Scan(&version)
		if errors.Is(err, pgx.ErrNoRows) ||
			err == nil && version != list[0].Version {
			return nil
		} else if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM event_passages
			WHERE event_id = $1`, eventID); err != nil {
			return err
		}
		for i, p := range list {
			v, _ := json.Marshal(vectors[i])
			if _, err := tx.Exec(ctx, `INSERT INTO event_passages
				(event_id, title, body, model, embedding)
				VALUES ($1, $2, $3, $4, $5)`, eventID, p.Title, p.Body,
				s.Embedder, string(v)); err != nil {
				return err
			}
		}
		return nil
	})
}

// IndexAll dipakai setelah model embedding diganti.
func (s *Store) IndexAll(ctx context.Context) (int, error) {
	rows, _ := s.DB.Query(ctx, "SELECT id FROM events ORDER BY id")
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.Index(ctx, id); err != nil {
			return 0, fmt.Errorf("acara %d: %w", id, err)
		}
	}
	return len(ids), nil
}
