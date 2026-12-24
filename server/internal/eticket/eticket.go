// Package eticket membuat e-tiket PDF dan mengirimnya lewat email.
package eticket

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Ticket adalah semua yang dicetak di e-tiket satu pesanan.
type Ticket struct {
	OrderID  int
	Status   string
	Event    string
	Venue    string
	StartsAt time.Time
	Type     string
	Name     string // pemesan
	Email    string
	Codes    []string
}

type Service struct {
	db      *pgxpool.Pool
	send    func(context.Context, Mail) error
	domain  string // bagian belakang Message-ID
	baseURL string
}

func NewService(db *pgxpool.Pool, m Mailer, baseURL string) *Service {
	return &Service{db: db, send: m.Send, domain: m.Domain(),
		baseURL: baseURL}
}

// Deliver mengirim e-tiket untuk pesanan yang sudah lunas. Aman
// dipanggil berulang: email yang sudah tercatat tidak dikirim lagi.
func (s *Service) Deliver(ctx context.Context, orderID int) error {
	t, err := s.ticket(ctx, orderID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && t.Status != "paid" {
		return nil // dibatalkan sebelum giliran kita
	} else if err != nil {
		return err
	}
	id := fmt.Sprintf("e-tiket-%d@%s", orderID, s.domain)
	var sent bool
	err = s.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sent_emails
		WHERE message_id = $1)`, id).Scan(&sent)
	if err != nil || sent {
		return err
	}
	pdf, err := render(t)
	if err != nil {
		return err
	}
	err = s.send(ctx, Mail{ID: id, Name: t.Name, To: t.Email,
		Subject: "E-tiket " + t.Event, Text: s.text(t),
		File: fmt.Sprintf("e-tiket-%d.pdf", orderID), PDF: pdf})
	if err != nil {
		return err
	}
	// Mati tepat di sini berarti email yang sama terkirim lagi, dengan
	// Message-ID yang sama. Celah ini tidak dapat ditutup: server surat
	// tidak ikut dalam transaksi basis data.
	_, err = s.db.Exec(ctx, `INSERT INTO sent_emails (message_id)
		VALUES ($1) ON CONFLICT DO NOTHING`, id)
	return err
}

func (s *Service) ticket(ctx context.Context, orderID int) (Ticket,
	error) {
	t := Ticket{OrderID: orderID}
	err := s.db.QueryRow(ctx, `SELECT o.status, e.title, e.venue,
		e.starts_at, tt.name, u.name, u.email,
		coalesce((SELECT array_agg(t.code ORDER BY t.id) FROM tickets t
			WHERE t.order_id = o.id), '{}')
		FROM orders o
		JOIN ticket_types tt ON tt.id = o.ticket_type_id
		JOIN events e ON e.id = tt.event_id
		JOIN users u ON u.id = o.user_id WHERE o.id = $1`, orderID).
		Scan(&t.Status, &t.Event, &t.Venue, &t.StartsAt, &t.Type, &t.Name,
			&t.Email, &t.Codes)
	return t, err
}

func (s *Service) text(t Ticket) string {
	return fmt.Sprintf(`Halo %s,

Pesanan #%d sudah lunas. E-tiketnya terlampir sebagai PDF.

%s
%s
%s
%d tiket %s

Tiket yang sama dapat dibuka di %s/app/tickets, juga
tanpa jaringan. Jangan bagikan kode tiket kepada orang lain.
`, t.Name, t.OrderID, t.Event, when(t.StartsAt), t.Venue, len(t.Codes),
		t.Type, s.baseURL)
}

var (
	wib    = time.FixedZone("WIB", 7*60*60)
	months = [...]string{"Januari", "Februari", "Maret", "April", "Mei",
		"Juni", "Juli", "Agustus", "September", "Oktober", "November",
		"Desember"}
)

func when(t time.Time) string {
	t = t.In(wib)
	return fmt.Sprintf("%d %s %d, pukul %s WIB", t.Day(),
		months[t.Month()-1], t.Year(), t.Format("15.04"))
}
