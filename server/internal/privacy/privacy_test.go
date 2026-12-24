package privacy

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/eticket"
)

const rina = 4 // peserta di data contoh

func newTest(t *testing.T) *Service {
	t.Helper()
	pool := dbtest.New(t)
	if err := db.Seed(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return &Service{DB: pool}
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func get[T any](t *testing.T, pool *pgxpool.Pool, sql string,
	args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(t.Context(), sql, args...).Scan(
		&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// live mengisi setiap tabel yang dapat memuat data Rina. Pesanan 1 lunas,
// pesanan 2 menunggu pembayaran. "jejak" menandai teks milik Rina.
func live(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	exec(t, pool, `
		INSERT INTO orders (user_id, ticket_type_id, quantity, unit_price,
			status, idempotency_key, request_hash) VALUES
			(4, 3, 2, 75000, 'paid', 'jejak-kunci-1', 'jejak'),
			(4, 3, 1, 75000, 'pending', 'jejak-kunci-2', 'jejak');
		UPDATE ticket_types SET sold = 3 WHERE id = 3;
		INSERT INTO tickets (order_id, code) VALUES (1, 'TK-A'), (1, 'TK-B');
		INSERT INTO payments (id, order_id, amount, status)
			VALUES ('bayar-1', 1, 150000, 'accepted');
		INSERT INTO sessions (token_hash, user_id, expires_at)
			VALUES ('jejak', 4, now() + interval '1 day');
		INSERT INTO devices VALUES ('jejak', 4, now());
		INSERT INTO push_subscriptions (endpoint, user_id, p256dh, auth, lang)
			VALUES ('https://push.example/jejak', 4, 'k', 'a', 'id');
		INSERT INTO reminders (user_id, event_id) VALUES (4, 2);
		INSERT INTO outbox (key, body) VALUES ('reminder.due',
			'{"event_id": 2, "endpoint": "https://push.example/jejak"}');
		INSERT INTO assistant_answers (conversation_id, user_id, question,
			answer, model, prompt, cost) VALUES (gen_random_uuid(), 4,
			'jejak tanya', 'jejak jawab', 'm', 1, 500);
		INSERT INTO order_requests (user_id, ticket_type_id, quantity,
			idempotency_key, state, order_id)
			VALUES (4, 3, 1, 'jejak-antre', 'succeeded', 2);
		INSERT INTO consents (user_id, purpose, notice)
			VALUES (4, 'newsletter', '2026-12-24')`)
}

// TestInventory membandingkan inventaris dengan skema sesungguhnya:
// kolom baru yang belum diputuskan nasibnya membuat test ini gagal.
func TestInventory(t *testing.T) {
	pool := dbtest.New(t)
	rows, _ := pool.Query(t.Context(), `SELECT table_name::text,
		array_agg(column_name::text) FROM information_schema.columns
		WHERE table_schema = 'public' GROUP BY 1`)
	var name string
	var columns []string
	found := map[string]bool{}
	_, err := pgx.ForEachRow(rows, []any{&name, &columns}, func() error {
		found[name] = true
		entry, ok := Inventory[name]
		if !ok {
			t.Errorf("tabel %s belum ada di inventaris", name)
			return nil
		}
		listed := slices.Concat(entry.Personal, entry.Other)
		for _, c := range columns {
			if !slices.Contains(listed, c) {
				t.Errorf("%s.%s belum ada di inventaris", name, c)
			}
		}
		if len(listed) != len(columns) {
			t.Errorf("%s: %d kolom di inventaris, %d di basis data", name,
				len(listed), len(columns))
		}
		if len(entry.Personal) > 0 && (entry.Purpose == "" ||
			entry.Basis == "" || entry.Keep == "" || entry.Export == "") {
			t.Errorf("%s: tujuan, dasar, masa simpan, dan ekspor wajib",
				name)
		}
		columns = nil
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range Inventory {
		if !found[name] {
			t.Errorf("tabel %s sudah tidak ada", name)
		}
	}
}

// TestInventoryDocument: docs/data-pribadi.md memuat tabel yang sama.
func TestInventoryDocument(t *testing.T) {
	doc, err := os.ReadFile("../../../docs/data-pribadi.md")
	if err != nil {
		t.Fatal(err)
	}
	var want strings.Builder
	WriteInventory(&want)
	if !strings.Contains(string(doc), want.String()) {
		t.Error("salin keluaran \"tiketkampus inventaris\" ke " +
			"docs/data-pribadi.md")
	}
}

func TestExport(t *testing.T) {
	s := newTest(t)
	live(t, s.DB)
	doc, err := s.Export(t.Context(), rina)
	if err != nil {
		t.Fatal(err)
	}
	for name, entry := range Inventory {
		if entry.Export != "" && !strings.HasPrefix(entry.Export, "tidak") &&
			!strings.Contains(string(doc), `"`+entry.Export+`"`) {
			t.Errorf("%s: bagian %q tidak ada", name, entry.Export)
		}
	}
	for _, want := range []string{"rina@mhs.example", "TK-B", "bayar-1",
		"Konser Amal", "push.example/jejak", "jejak tanya", "newsletter"} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("unduhan tidak memuat %q", want)
		}
	}
	for _, secret := range []string{"argon2id", "token", "hash"} {
		if strings.Contains(string(doc), secret) {
			t.Errorf("unduhan memuat %q", secret)
		}
	}
	other, err := s.Export(t.Context(), 1)
	if err != nil || strings.Contains(string(other), "jejak") {
		t.Errorf("data Rina di unduhan orang lain: %v", err)
	}
}

// traces mencari orang itu di SETIAP tabel, bukan hanya di tabel yang
// diingat penulis Erase.
func traces(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	var left []string
	for name, entry := range Inventory {
		rows, _ := pool.Query(t.Context(), `SELECT t::text FROM `+
			pgx.Identifier{name}.Sanitize()+` t WHERE t::text ~*
			'rina|jejak|6a656a616b'`) // "jejak" sebagai bytea
		found, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(entry.Personal, "user_id") && name != "erasures" {
			n := get[int](t, pool, `SELECT count(*) FROM `+name+
				` WHERE user_id = 4`)
			if n > 0 {
				found = append(found, fmt.Sprintf("user_id di %d baris", n))
			}
		}
		for _, f := range found {
			left = append(left, name+": "+f)
		}
	}
	return left
}

func TestErase(t *testing.T) {
	s := newTest(t)
	live(t, s.DB)
	if n := len(traces(t, s.DB)); n < 15 {
		t.Fatalf("hanya %d jejak sebelum dihapus: test-nya buta", n)
	}
	if err := s.Erase(t.Context(), rina); err != nil {
		t.Fatal(err)
	}
	for _, left := range traces(t, s.DB) {
		t.Error("tertinggal di", left)
	}
	// Yang memang harus tinggal: angka penjualan, tiket, biaya asisten.
	if got := get[string](t, s.DB, `SELECT string_agg(status, ' '
		ORDER BY id) FROM orders`); got != "paid cancelled" {
		t.Errorf("pesanan: %s", got)
	}
	if n := get[int](t, s.DB, `SELECT sold FROM ticket_types
		WHERE id = 3`); n != 2 {
		t.Errorf("terjual %d, seharusnya 2", n)
	}
	if n := get[int](t, s.DB, `SELECT count(*) FROM tickets`); n != 2 {
		t.Errorf("%d kode tiket", n)
	}
	if n := get[int](t, s.DB, `SELECT sum(cost)::int
		FROM assistant_answers`); n != 500 {
		t.Errorf("biaya asisten %d", n)
	}
}

func TestEraseOwner(t *testing.T) {
	s := newTest(t)
	if err := s.Erase(t.Context(), 1); !errors.Is(err, ErrOwnsEvents) {
		t.Fatal(err)
	}
	if n := get[int](t, s.DB, `SELECT count(*) FROM erasures`); n != 0 {
		t.Error("penghapusan yang gagal ikut dicatat")
	}
}

// TestEraseAgain: cadangan dipulihkan, Rina kembali, lalu dihapus lagi.
func TestEraseAgain(t *testing.T) {
	s := newTest(t)
	n, err := s.EraseAgain(t.Context(), strings.NewReader("4\n999\n"))
	if n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if left := traces(t, s.DB); len(left) > 0 {
		t.Error(left)
	}
}

func TestExpire(t *testing.T) {
	s := newTest(t)
	live(t, s.DB)
	// Pekerja boleh berjalan setiap jam tanpa menyentuh data yang masih
	// dipakai.
	if n, err := s.Expire(t.Context()); n != 0 || err != nil {
		t.Fatal(n, err)
	}
	// Setahun lebih berlalu: semua waktu digeser mundur.
	exec(t, s.DB, `
		UPDATE orders SET status = 'cancelled' WHERE id = 2;
		UPDATE events SET starts_at = starts_at - interval '400 days';
		UPDATE sessions SET expires_at = expires_at - interval '400 days';
		UPDATE devices SET created_at = now() - interval '400 days';
		UPDATE assistant_answers SET created_at = now() - interval '31 days';
		UPDATE order_requests SET created_at = now() - interval '31 days';
		UPDATE consents SET withdrawn_at = now() - interval '400 days';
		INSERT INTO sent_emails VALUES ('m', now() - interval '31 days');
		INSERT INTO erasures VALUES (9, now() - interval '61 days')`)
	if _, err := s.Expire(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"tickets", "sessions", "devices",
		"reminders", "assistant_answers", "order_requests", "consents",
		"sent_emails", "erasures"} {
		if n := get[int](t, s.DB, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s: masih %d baris", table, n)
		}
	}
	if n := get[int](t, s.DB, `SELECT count(*) FROM orders
		WHERE user_id IS NULL AND idempotency_key IS NULL`); n != 2 {
		t.Errorf("%d pesanan dilepas, seharusnya 2", n)
	}
}

type outboxMailer struct {
	sent   []eticket.Mail
	before func()
}

func (*outboxMailer) Domain() string { return "kampus.example" }

func (m *outboxMailer) Send(_ context.Context, e eticket.Mail) error {
	m.sent = append(m.sent, e)
	if m.before != nil {
		m.before()
	}
	return nil
}

func TestNewsletter(t *testing.T) {
	s, m := newTest(t), &outboxMailer{}
	send := func(want int) {
		t.Helper()
		n, err := s.SendNewsletter(t.Context(), m, "https://tk.example",
			time.Now())
		if n != want || err != nil {
			t.Fatalf("terkirim %d, %v; seharusnya %d", n, err, want)
		}
	}
	send(0) // belum ada yang menyetujui: tidak ada yang dikirimi
	if _, err := s.SetNewsletter(t.Context(), rina, true,
		"2020-01-01"); !errors.Is(err, ErrNotice) {
		t.Fatal(err)
	}
	for range 2 { // ketukan ganda tetap satu persetujuan
		c, err := s.SetNewsletter(t.Context(), rina, true, Notice)
		if err != nil || !c.Granted || c.Since == nil {
			t.Fatal(c, err)
		}
	}
	send(1)
	send(0) // minggu yang sama
	if m.sent[0].To != "rina@mhs.example" ||
		!strings.Contains(m.sent[0].Text, m.sent[0].Unsubscribe) {
		t.Errorf("%+v", m.sent[0])
	}
	_, id, _ := strings.Cut(m.sent[0].Unsubscribe, "/berhenti/")
	for range 2 {
		if err := s.Withdraw(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Withdraw(t.Context(), "x"); !errors.Is(err, ErrNoConsent) {
		t.Error(err)
	}
	c, err := s.Newsletter(t.Context(), rina)
	if c.Granted || err != nil {
		t.Error(c, err)
	}
	// UKM menarik persetujuan sementara email HMIF sedang dikirim.
	exec(t, s.DB, `DELETE FROM sent_emails; DELETE FROM consents;
		INSERT INTO consents (user_id, purpose, notice)
		VALUES (1, 'newsletter', 'x'), (2, 'newsletter', 'x')`)
	m.before = func() {
		exec(t, s.DB, `UPDATE consents SET withdrawn_at = now()`)
	}
	send(1)
}
