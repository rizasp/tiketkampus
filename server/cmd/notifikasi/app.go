package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/service"
)

// notifier mengubah pesan menjadi surat.
type notifier struct {
	db     *pgxpool.Pool // hanya catatan "sudah dikirim" dan outbox
	app    service.Client
	domain string // bagian belakang Message-ID
	send   func(context.Context, Mail) error
	vapid  vapid
	client *http.Client // menuju push service
	now    func() time.Time
}

// Bentuk di bawah hanya memuat yang dipakai layanan ini. Field lain yang
// dikirim aplikasi utama dilewati (Subbab 24.6).

// ticket adalah semua yang dicetak di e-tiket satu pesanan.
type ticket struct {
	OrderID  int       `json:"order_id"`
	Event    string    `json:"event"`
	Venue    string    `json:"venue"`
	StartsAt time.Time `json:"starts_at"`
	Type     string    `json:"type"`
	Name     string    `json:"name"` // pemesan
	Email    string    `json:"email"`
	Codes    []string  `json:"codes"`
	Passes   []string  `json:"passes"` // isi QR; boleh tidak ada
	URL      string    `json:"url"`
}

type reminder struct {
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

type newsletter struct {
	Name        string   `json:"name"`
	Email       string   `json:"email"`
	Events      []string `json:"events"`
	Unsubscribe string   `json:"unsubscribe"`
}

// ask menanyakan isi satu surat. ok = false berarti suratnya tidak perlu
// lagi: pesanan batal, acara sudah mulai, atau persetujuan ditarik.
func ask[T any](ctx context.Context, n *notifier, path string) (v T,
	ok bool, err error) {
	err = n.app.Do(ctx, "GET", path, nil, &v)
	if errors.Is(err, service.ErrGone) {
		return v, false, nil
	}
	return v, err == nil, err
}

// once mengirim surat yang dibuat write, kecuali id-nya sudah tercatat.
func (n *notifier) once(ctx context.Context, id string,
	write func() (Mail, bool, error)) error {
	id += "@" + n.domain
	var sent bool
	err := n.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sent_emails
		WHERE message_id = $1)`, id).Scan(&sent)
	if err != nil || sent {
		return err
	}
	m, ok, err := write()
	if err != nil || !ok {
		return err
	}
	m.ID = id
	if err := n.send(ctx, m); err != nil {
		return err
	}
	// Mati tepat di sini berarti email yang sama terkirim lagi, dengan
	// Message-ID yang sama. Celah ini tidak dapat ditutup: server surat
	// tidak ikut dalam transaksi basis data.
	_, err = n.db.Exec(ctx, `INSERT INTO sent_emails (message_id)
		VALUES ($1) ON CONFLICT DO NOTHING`, id)
	return err
}

// expire menghapus catatan yang berumur lebih dari 30 hari.
func (n *notifier) expire(ctx context.Context) (int, error) {
	tag, err := n.db.Exec(ctx, `DELETE FROM sent_emails
		WHERE sent_at < now() - interval '30 days'`)
	return int(tag.RowsAffected()), err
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
