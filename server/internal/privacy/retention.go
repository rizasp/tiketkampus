package privacy

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Rule adalah satu masa simpan. Kalimatnya tampil di /privasi dan
// SQL-nya dijalankan worker, jadi janji dan perbuatan tidak terpisah.
type Rule struct {
	Data, Keep string
	sql        []string
}

// past memilih pesanan untuk acara yang mulai lebih dari setahun lalu.
const past = `(SELECT o.id FROM orders o
	JOIN ticket_types t ON t.id = o.ticket_type_id
	JOIN events e ON e.id = t.event_id
	WHERE e.starts_at < now() - interval '1 year'
		AND o.status <> 'pending' AND o.user_id IS NOT NULL)`

var Rules = []Rule{
	{"Tiket dan hubungan pesanan dengan akunmu",
		"1 tahun sesudah acara", []string{
			`DELETE FROM tickets WHERE order_id IN ` + past,
			`UPDATE orders SET user_id = NULL, idempotency_key = NULL,
				request_hash = NULL WHERE id IN ` + past}},
	{"Catatan masuk acara: tiket, pintu, dan waktunya",
		"30 hari sesudah acara", []string{
			`DELETE FROM check_ins c USING tickets k, orders o,
				ticket_types t, events e
				WHERE k.id = c.ticket_id AND o.id = k.order_id
				AND t.id = o.ticket_type_id AND e.id = t.event_id
				AND e.starts_at < now() - interval '30 days'`}},
	{"Tempat di antrean penjualan", "30 hari", []string{
		`DELETE FROM order_requests WHERE state <> 'queued'
			AND created_at < now() - interval '30 days'`}},
	{"Pertanyaan ke asisten dan jawabannya", "30 hari", []string{
		`DELETE FROM assistant_answers
			WHERE created_at < now() - interval '30 days'`}},
	{"Sesi login", "paling lama 7 hari", []string{
		`DELETE FROM sessions WHERE expires_at < now()`}},
	{"Tanda browser yang pernah dipakai masuk", "180 hari", []string{
		`DELETE FROM devices
			WHERE created_at < now() - interval '180 days'`}},
	{"Catatan pengingat yang sudah dikirim", "7 hari sesudah acara",
		[]string{`DELETE FROM reminders r USING events e
			WHERE e.id = r.event_id
			AND e.starts_at < now() - interval '7 days'`}},
	{"Bukti persetujuan yang sudah ditarik", "1 tahun", []string{
		`DELETE FROM consents
			WHERE withdrawn_at < now() - interval '1 year'`}},
	{"Nomor akun yang sudah dihapus", "60 hari", []string{
		`DELETE FROM erasures
			WHERE erased_at < now() - interval '60 days'`}},
	{"Catatan email yang sudah terkirim", "30 hari", []string{
		`DELETE FROM sent_emails
			WHERE sent_at < now() - interval '30 days'`}},
}

// Expire menjalankan semua masa simpan dan mengembalikan jumlah baris
// yang dihapus atau dilepas. Setiap aturan satu transaksi.
func (s *Service) Expire(ctx context.Context) (int, error) {
	total := 0
	for _, r := range Rules {
		err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			for _, sql := range r.sql {
				tag, err := tx.Exec(ctx, sql)
				if err != nil {
					return fmt.Errorf("%s: %w", r.Data, err)
				}
				total += int(tag.RowsAffected())
			}
			return nil
		})
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
