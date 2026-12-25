package privacy

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/outbox"
)

// NewsletterDue adalah isi pesan "newsletter.due": satu edisi untuk satu
// persetujuan. Nama dan emailnya tidak ikut (Subbab 24.5).
type NewsletterDue struct {
	ConsentID string `json:"consent_id"`
	Issue     string `json:"issue"`
}

// SendNewsletter meminta layanan notifikasi mengirim kabar acara dua
// minggu ke depan, satu pesan untuk setiap persetujuan. Isinya diminta
// layanan itu tepat sebelum mengirim: orang yang menarik persetujuan
// ketika pengiriman berjalan tidak mendapat email lagi.
func (s *Service) SendNewsletter(ctx context.Context, now time.Time) (
	int, error) {
	year, week := now.ISOWeek()
	issue := fmt.Sprintf("kabar-%d-%02d", year, week)
	n := 0
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		rows, _ := tx.Query(ctx, `SELECT id::text FROM consents
			WHERE purpose = 'newsletter' AND withdrawn_at IS NULL
			AND EXISTS (SELECT FROM events
				WHERE starts_at BETWEEN $1 AND $2)`,
			now, now.AddDate(0, 0, 14))
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, id := range ids {
			err := outbox.Add(ctx, tx, "newsletter.due",
				NewsletterDue{ConsentID: id, Issue: issue})
			if err != nil {
				return err
			}
		}
		n = len(ids)
		return nil
	})
	return n, err
}
