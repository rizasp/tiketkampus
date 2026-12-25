// Package privacy memuat apa yang diketahui TiketKampus tentang orang,
// berapa lama disimpan, dan cara mengeluarkan atau menghapusnya.
package privacy

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// Table adalah catatan satu tabel di rekam kegiatan pemrosesan. Setiap
// kolom harus disebut, di Personal atau di Other; TestInventory
// membandingkannya dengan basis data yang sesungguhnya.
type Table struct {
	Personal []string // menyangkut orang yang dapat dikenali
	Other    []string
	Purpose  string // wajib bila Personal tidak kosong
	Basis    string // kontrak, persetujuan, kepentingan sah, atau ...
	Keep     string // berapa lama; angkanya ada di Rules
	Export   string // bagian di berkas unduhan, atau alasan tidak ada
}

const (
	contract   = "kontrak"
	consent    = "persetujuan"
	legitimate = "kepentingan sah"
	obligation = "kewajiban hukum"
	bearer     = "tidak: rahasia yang membuka akun"
)

// Inventory memuat seluruh skema, bukan hanya tabel yang terasa pribadi.
var Inventory = map[string]Table{
	"users": {
		Personal: []string{"id", "email", "name", "role", "password_hash",
			"created_at"},
		Purpose: "akun", Basis: contract, Keep: "selama akun ada",
		Export: "account"},
	"sessions": {
		Personal: []string{"token_hash", "user_id", "created_at",
			"last_seen_at", "expires_at"},
		Purpose: "tetap masuk", Basis: contract, Keep: "7 hari",
		Export: bearer},
	"devices": {
		Personal: []string{"device_hash", "user_id", "created_at"},
		Purpose:  "melindungi login", Basis: legitimate, Keep: "180 hari",
		Export: bearer},
	"orders": {
		Personal: []string{"user_id", "idempotency_key", "request_hash"},
		Other: []string{"id", "ticket_type_id", "quantity", "unit_price",
			"status", "created_at", "expires_at", "extensions"},
		Purpose: "menjual tiket", Basis: contract,
		Keep:   "1 tahun sesudah acara, lalu dilepas dari orangnya",
		Export: "orders"},
	"tickets": {
		Personal: []string{"code"}, Other: []string{"id", "order_id"},
		Purpose: "masuk acara", Basis: contract,
		Keep: "1 tahun sesudah acara", Export: "orders"},
	"check_ins": {
		Personal: []string{"ticket_id", "gate", "user_id", "scanned_at"},
		Other:    []string{"id", "seq"},
		Purpose:  "satu tiket untuk satu orang", Basis: contract,
		Keep: "30 hari sesudah acara", Export: "check_ins"},
	"order_requests": {
		Personal: []string{"id", "user_id", "ticket_type_id", "quantity",
			"idempotency_key", "state", "problem", "order_id",
			"created_at"},
		Other:   []string{"seq"},
		Purpose: "antrean penjualan", Basis: contract, Keep: "30 hari",
		Export: "order_requests"},
	"payments": {
		Personal: []string{"id"}, // gerbang tahu siapa pembayarnya
		Other:    []string{"order_id", "amount", "status", "received_at"},
		Purpose:  "pembukuan", Basis: obligation,
		Keep: "selama pembukuan wajib disimpan", Export: "orders"},
	"push_subscriptions": {
		Personal: []string{"endpoint", "user_id", "p256dh", "auth", "lang",
			"created_at"},
		Purpose: "pengingat acara", Basis: consent,
		Keep: "sampai dimatikan", Export: "reminders"},
	"reminders": {
		Personal: []string{"user_id", "event_id", "claimed_at"},
		Purpose:  "tidak mengingatkan dua kali", Basis: consent,
		Keep: "7 hari sesudah acara", Export: "reminders"},
	"assistant_answers": {
		Personal: []string{"conversation_id", "user_id", "question",
			"answer", "rating", "created_at"},
		Other: []string{"id", "status", "model", "prompt",
			"input_tokens", "output_tokens", "cost"},
		Purpose: "menjawab dan memperbaiki asisten", Basis: legitimate,
		Keep: "30 hari", Export: "questions"},
	"consents": {
		Personal: []string{"id", "user_id", "purpose", "notice",
			"granted_at", "withdrawn_at"},
		Purpose: "bukti persetujuan", Basis: obligation,
		Keep:   "1 tahun sesudah ditarik, atau sampai akun dihapus",
		Export: "consents"},
	"erasures": {
		Personal: []string{"user_id", "erased_at"},
		Purpose:  "menghapus lagi sesudah pemulihan", Basis: obligation,
		Keep: "60 hari", Export: "tidak: akunnya sudah tidak ada"},
	"outbox": {
		Personal: []string{"body"}, // alamat push di "reminder.due"
		Other: []string{"id", "message_id", "key", "created_at",
			"sent_at", "trace"},
		Purpose: "mengantar pekerjaan", Basis: contract, Keep: "7 hari",
		Export: "tidak: salinan sementara dari tabel lain"},
	"events": {
		Personal: []string{"organizer_id"},
		Other: []string{"id", "title", "venue", "starts_at", "description",
			"category", "created_at", "poster_key", "version"},
		Purpose: "menerbitkan acara", Basis: contract,
		Keep: "selama acara diterbitkan", Export: "events"},

	"visits":           {Other: []string{"day", "page", "source", "views"}},
	"backups":          {Other: []string{"finished_at", "kind"}},
	"sent_emails":      {Other: []string{"message_id", "sent_at"}},
	"goose_db_version": {Other: []string{"id", "version_id", "is_applied", "tstamp"}},
	"ticket_types": {Other: []string{"id", "event_id", "name", "price",
		"quota", "sold", "queued"}},
	"event_info": {Other: []string{"event_id", "position", "question",
		"answer"}},
	"event_passages": {Other: []string{"id", "event_id", "title", "body",
		"model", "embedding"}},
}

// WriteInventory menulis tabel yang memuat data pribadi sebagai Markdown.
func WriteInventory(w io.Writer) {
	fmt.Fprintln(w, "| Tabel | Data pribadi | Tujuan | Dasar | Disimpan |")
	fmt.Fprintln(w, "| --- | --- | --- | --- | --- |")
	for _, name := range slices.Sorted(maps.Keys(Inventory)) {
		if t := Inventory[name]; len(t.Personal) > 0 {
			fmt.Fprintf(w, "| `%s` | %s | %s | %s | %s |\n", name,
				strings.Join(t.Personal, ", "), t.Purpose, t.Basis, t.Keep)
		}
	}
}
