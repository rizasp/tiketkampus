package privacy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/eticket"
)

// Mailer dipenuhi eticket.Mailer.
type Mailer interface {
	Domain() string
	Send(ctx context.Context, m eticket.Mail) error
}

// SendNewsletter mengirim kabar acara dua minggu ke depan. Penerimanya
// dibaca satu per satu tepat sebelum dikirim: orang yang menarik
// persetujuan ketika pengiriman berjalan tidak mendapat email lagi.
func (s *Service) SendNewsletter(ctx context.Context, m Mailer,
	baseURL string, now time.Time) (int, error) {
	year, week := now.ISOWeek()
	issue := fmt.Sprintf("kabar-%d-%02d", year, week)
	rows, _ := s.DB.Query(ctx, `SELECT e.title || ' (' || e.venue || ')'
		|| E'\n' || $3 || '/events/' || e.id FROM events e
		WHERE e.starts_at BETWEEN $1 AND $2 ORDER BY e.starts_at, e.id`,
		now, now.AddDate(0, 0, 14), baseURL)
	events, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(events) == 0 {
		return 0, err
	}
	rows, _ = s.DB.Query(ctx, `SELECT id::text FROM consents
		WHERE purpose = 'newsletter' AND withdrawn_at IS NULL`)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	var failed []error
	sent := 0
	for _, id := range ids {
		var name, email string
		mail := issue + "-" + id + "@" + m.Domain()
		err := s.DB.QueryRow(ctx, `SELECT u.name, u.email FROM consents c
			JOIN users u ON u.id = c.user_id
			WHERE c.id = $1 AND c.withdrawn_at IS NULL AND NOT EXISTS (
				SELECT FROM sent_emails WHERE message_id = $2)`, id, mail).
			Scan(&name, &email)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // baru saja ditarik, atau minggu ini sudah dikirim
		} else if err != nil {
			return sent, err
		}
		stop := baseURL + "/berhenti/" + id
		err = m.Send(ctx, eticket.Mail{ID: mail, Name: name, To: email,
			Subject: "Acara kampus dua minggu ke depan",
			Text: "Halo " + name + ",\n\n" + strings.Join(events, "\n\n") +
				"\n\nEmail ini dikirim karena kamu memintanya di akunmu." +
				"\nBerhenti menerima: " + stop + "\n",
			Unsubscribe: stop})
		if err != nil { // satu alamat mati tidak menghentikan sisanya
			failed = append(failed, err)
			continue
		}
		_, err = s.DB.Exec(ctx, `INSERT INTO sent_emails (message_id)
			VALUES ($1) ON CONFLICT DO NOTHING`, mail)
		if err != nil {
			return sent, err
		}
		sent++
	}
	return sent, errors.Join(failed...)
}
