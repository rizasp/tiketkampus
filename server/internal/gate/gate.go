// Package gate menyiapkan data satu pintu masuk dan mencatat siapa yang
// sudah masuk. Aturan memeriksanya sendiri ada di paket pass.
package gate

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/order"
	"tiketkampus/internal/pass"
)

type Service struct {
	DB  *pgxpool.Pool
	Key *pass.Signer
}

// Door adalah bekal ponsel petugas untuk satu acara. Tidak ada nama atau
// email pembeli di dalamnya, dan tidak ada kunci rahasia: ponsel yang
// hilang tidak dapat dipakai membuat e-tiket.
type Door struct {
	Event       order.EventInfo `json:"event"`
	PublicKeys  [][]byte        `json:"public_keys"`
	TicketTypes []TicketType    `json:"ticket_types"`
	Issued      int             `json:"issued"` // tiket yang berlaku
	Revoked     []string        `json:"revoked"`
	Entered     []pass.Entry    `json:"entered"`
}

type TicketType struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Door mengumpulkannya. Yang dikirim bukan daftar tiket yang sah,
// melainkan yang TIDAK sah: tiket yang dijual sesudah ini tetap dikenali
// dari tanda tangannya.
func (s *Service) Door(ctx context.Context, eventID int) (Door, error) {
	d := Door{PublicKeys: s.Key.Public()}
	b := &pgx.Batch{}
	b.Queue(`SELECT id, title, venue, starts_at FROM events
		WHERE id = $1`, eventID).QueryRow(func(row pgx.Row) error {
		return row.Scan(&d.Event.ID, &d.Event.Title, &d.Event.Venue,
			&d.Event.StartsAt)
	})
	b.Queue(`SELECT id, name FROM ticket_types WHERE event_id = $1
		ORDER BY price, id`, eventID).Query(func(rows pgx.Rows) (err error) {
		d.TicketTypes, err = pgx.CollectRows(rows,
			pgx.RowToStructByPos[TicketType])
		return err
	})
	const tickets = ` FROM tickets t JOIN orders o ON o.id = t.order_id
		JOIN ticket_types tt ON tt.id = o.ticket_type_id
		WHERE tt.event_id = $1 AND o.status `
	b.Queue(`SELECT count(*)`+tickets+`= 'paid'`, eventID).
		QueryRow(func(row pgx.Row) error { return row.Scan(&d.Issued) })
	b.Queue(`SELECT t.code`+tickets+`<> 'paid' ORDER BY t.id`, eventID).
		Query(func(rows pgx.Rows) (err error) {
			d.Revoked, err = pgx.CollectRows(rows, pgx.RowTo[string])
			return err
		})
	b.Queue(`SELECT DISTINCT ON (t.id) t.code, c.gate, c.scanned_at
		FROM check_ins c JOIN tickets t ON t.id = c.ticket_id
		JOIN orders o ON o.id = t.order_id
		JOIN ticket_types tt ON tt.id = o.ticket_type_id
		WHERE tt.event_id = $1 ORDER BY t.id, c.seq`, eventID).
		Query(func(rows pgx.Rows) (err error) {
			d.Entered, err = pgx.CollectRows(rows,
				pgx.RowToStructByPos[pass.Entry])
			return err
		})
	return d, s.DB.SendBatch(ctx, b).Close()
}

// Scan adalah satu pemindaian yang dilaporkan ponsel.
type Scan struct {
	ID     string    `json:"id"`     // UUID buatan ponsel
	Ticket string    `json:"ticket"` // isi QR, atau kode yang diketik
	At     time.Time `json:"at"`
}

// Outcome adalah jawaban untuk satu Scan.
type Outcome struct {
	ID     string      `json:"id"`
	Result string      `json:"result"` // lihat konstanta di bawah
	Code   string      `json:"code,omitempty"`
	First  *pass.Entry `json:"first,omitempty"` // bila duplicate
}

const (
	Accepted  = "accepted"
	Duplicate = "duplicate" // tiket ini sudah tercatat lebih dulu
	Revoked   = "revoked"
	Unknown   = "unknown" // palsu, atau bukan tiket acara ini
)

// Record mencatat pemindaian satu per satu. Aman diulang: kiriman kedua
// dengan ID yang sama mendapat jawaban yang sama.
func (s *Service) Record(ctx context.Context, eventID, userID int,
	gate string, scans []Scan) ([]Outcome, error) {
	list := make([]Outcome, len(scans))
	for i, scan := range scans {
		// Satu transaksi untuk satu tiket: dua ponsel yang mengirim
		// tumpukan bersamaan tidak saling menunggu.
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) (err error) {
			list[i], err = s.record(ctx, tx, eventID, userID, gate, scan)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

func (s *Service) record(ctx context.Context, tx pgx.Tx, eventID,
	userID int, gate string, scan Scan) (Outcome, error) {
	out := Outcome{ID: scan.ID, Result: Unknown}
	// Ponsel dapat diutak-atik pemiliknya, jadi keputusannya tidak
	// dipercaya begitu saja: aturan yang sama dijalankan lagi di sini.
	code := pass.Code(scan.Ticket)
	t, err := pass.Open(scan.Ticket, s.Key.Public())
	switch {
	case err == nil && t.EventID == eventID:
		code = t.Code
	case !errors.Is(err, pass.ErrFormat) || code == "":
		return out, nil
	}
	var ticketID int
	var status string
	err = tx.QueryRow(ctx, `SELECT t.id, o.status FROM tickets t
		JOIN orders o ON o.id = t.order_id
		JOIN ticket_types tt ON tt.id = o.ticket_type_id
		WHERE t.code = $1 AND tt.event_id = $2 FOR UPDATE OF t`,
		code, eventID).Scan(&ticketID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Code = code
	if status != "paid" {
		out.Result = Revoked
		return out, nil
	}
	_, err = tx.Exec(ctx, `INSERT INTO check_ins (id, ticket_id, gate,
		user_id, scanned_at) VALUES ($1, $2, $3, $4, least($5, now()))
		ON CONFLICT (id) DO NOTHING`, scan.ID, ticketID, gate, userID,
		scan.At)
	if err != nil {
		return out, err
	}
	var first string
	e := pass.Entry{Code: code}
	err = tx.QueryRow(ctx, `SELECT id::text, gate, scanned_at
		FROM check_ins WHERE ticket_id = $1 ORDER BY seq LIMIT 1`,
		ticketID).Scan(&first, &e.Gate, &e.At)
	switch {
	case errors.Is(err, pgx.ErrNoRows): // ID ini milik tiket lain
		return Outcome{ID: scan.ID, Result: Unknown}, nil
	case err != nil:
		return out, err
	case first == scan.ID:
		out.Result = Accepted
	default:
		out.Result, out.First = Duplicate, &e
	}
	return out, nil
}
