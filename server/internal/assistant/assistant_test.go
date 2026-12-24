package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/llm"
)

// embedWords adalah embedding tiruan: setiap kata menyalakan satu
// dimensi. Cukup untuk menguji SQL tanpa model.
func embedWords(_ context.Context, texts ...string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		v := make([]float32, 768)
		for _, w := range strings.FieldsFunc(strings.ToLower(t),
			func(r rune) bool { return r < 'a' || r > 'z' }) {
			h := fnv.New32()
			h.Write([]byte(w))
			v[h.Sum32()%768] = 1
		}
		v[0] = 0.01 // jarak kosinus vektor nol tidak terdefinisi
		out[i] = v
	}
	return out, nil
}

// script memainkan jawaban yang sudah ditulis dan mencatat request.
type script struct {
	steps []llm.Answer
	err   error
	seen  []llm.Request
}

func (m *script) Stream(ctx context.Context, r llm.Request,
	onText func(string)) (llm.Answer, error) {
	m.seen = append(m.seen, r)
	if len(m.steps) == 0 {
		return llm.Answer{}, m.err
	}
	a := m.steps[0]
	m.steps = m.steps[1:]
	if a.Content != "" {
		onText(a.Content)
	}
	return a, ctx.Err()
}

func says(text string) llm.Answer {
	return llm.Answer{Message: llm.Message{Role: "assistant",
		Content: text}, Stop: "stop", Usage: llm.Usage{Input: 1000,
		Output: 50}}
}

func calls(name, args string) llm.Answer {
	c := llm.ToolCall{ID: "1", Type: "function"}
	c.Function.Name, c.Function.Arguments = name, args
	return llm.Answer{Message: llm.Message{Role: "assistant",
		ToolCalls: []llm.ToolCall{c}}, Stop: "tool_calls",
		Usage: llm.Usage{Input: 800, Output: 20}}
}

const rina = 4 // pengguna di data contoh

func newTest(t *testing.T, m *script) *Service {
	pool := dbtest.New(t)
	if err := db.Seed(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	store := &Store{DB: pool, Embed: embedWords, Embedder: "kata"}
	if n, err := store.IndexAll(t.Context()); n != 7 || err != nil {
		t.Fatal(n, err)
	}
	return New(Service{Store: store, Model: m, Name: "tiruan",
		Price:   Price{Input: 100, Cached: 10, Output: 500},
		Limits:  Limits{PerUser: 3, Budget: 1e9, Parallel: 1},
		Closing: context.Background(), Now: time.Now,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
}

type sent struct {
	name string
	data any
}

func run(t *testing.T, s *Service, conversation, q string) (*Turn,
	[]sent) {
	t.Helper()
	turn, err := s.Begin(t.Context(), rina, conversation, q)
	if err != nil {
		t.Fatal(err)
	}
	var got []sent
	turn.Run(t.Context(), func(name string, data any) {
		got = append(got, sent{name, data})
	})
	return turn, got
}

func names(got []sent) string {
	var out []string
	for _, x := range got {
		out = append(out, x.name)
	}
	return strings.Join(out, " ")
}

func row[T any](t *testing.T, s *Service, sql string, args ...any) T {
	t.Helper()
	var v T
	err := s.Store.DB.QueryRow(t.Context(), sql, args...).Scan(&v)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestAnswerWithSourcesAndCost(t *testing.T) {
	m := &script{steps: []llm.Answer{
		calls("search_events", `{"topic":"musik","when":"week"}`),
		says("Ada Malam Akustik Kampus, tiketnya Rp40.000.")}}
	s := newTest(t, m)
	turn, got := run(t, s, "", "acara musik minggu ini?")
	if names(got) != "status text done" {
		t.Fatal(names(got))
	}
	d := got[2].data.(done)
	if len(d.Sources) != 1 || d.Sources[0].EventID != 5 {
		t.Fatalf("sumber %v", d.Sources)
	}
	// 1.800 token masuk x 100 + 70 token keluar x 500
	if c := row[int64](t, s, `SELECT cost FROM assistant_answers
		WHERE id = $1 AND status = 'done'`, turn.ID); c != 215_000 {
		t.Fatalf("biaya %d", c)
	}
	// Pertanyaan berikutnya membawa riwayat dari server.
	m.steps = []llm.Answer{says("Pukul 19.30.")}
	run(t, s, turn.Conversation, "jam berapa?")
	if n := len(m.seen[len(m.seen)-1].Messages); n != 4 {
		t.Fatalf("%d pesan, seharusnya sistem + 2 riwayat + 1", n)
	}
	// Percakapan orang lain tidak terbaca walaupun ID-nya diketahui.
	other, err := s.Begin(t.Context(), 1, turn.Conversation, "apa tadi?")
	if err != nil || len(other.history) != 0 {
		t.Fatal(err, other.history)
	}
}

// Alat hanya dapat menampilkan kartu; tidak ada jalan ke pesanan.
func TestOfferNeverOrders(t *testing.T) {
	m := &script{steps: []llm.Answer{
		calls("propose_order", `{"ticket_type_id":3,"quantity":2}`),
		says("Tekan tombol di kartu untuk melanjutkan.")}}
	s := newTest(t, m)
	_, got := run(t, s, "", "pesankan dua tiket")
	if names(got) != "offer text done" ||
		got[0].data.(Offer).EventID != 2 {
		t.Fatalf("%v", got)
	}
	if n := row[int](t, s, "SELECT count(*) FROM orders"); n != 0 {
		t.Fatalf("%d pesanan", n)
	}
}

func TestOfferChecksArguments(t *testing.T) {
	s := newTest(t, &script{})
	ss := &session{Service: s, now: time.Now(),
		emit: func(name string, _ any) { t.Error("terkirim", name) }}
	for args, want := range map[string]string{
		`{"ticket_type_id":3,"quantity":9}`:   "quantity",
		`{"ticket_type_id":999,"quantity":1}`: "tidak dijual",
		`{"ticket_type_id":6,"quantity":1}`:   "tidak dijual", // lewat
		`{"ticket_type_id":9,"quantity":1}`:   "tinggal 0",
		`{"ticket_type_id":"3"}`:              "argumen",
	} {
		_, err := ss.proposeOrder(t.Context(), json.RawMessage(args))
		var te llm.ToolError
		if !errors.As(err, &te) || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", args, err)
		}
	}
}

func TestFilters(t *testing.T) {
	s := newTest(t, &script{})
	search := func(f Filter) string {
		f.From = time.Now()
		if f.To.IsZero() {
			f.To = f.From.AddDate(1, 0, 0)
		}
		found, err := s.Store.Events(t.Context(), f, 10)
		if err != nil {
			t.Fatal(err)
		}
		var ids strings.Builder
		for _, e := range found {
			ids.WriteString(string(rune('0' + e.ID)))
		}
		return ids.String()
	}
	free := 0
	_, week, _ := period("week", time.Now())
	for _, c := range []struct {
		name, want string
		f          Filter
	}{
		{"semua", "567123", Filter{}},
		{"minggu ini", "567", Filter{To: week}},
		{"masih ada", "56", Filter{To: week, AvailableOnly: true}},
		{"gratis", "3", Filter{MaxPrice: &free}},
	} {
		if got := search(c.f); got != c.want {
			t.Errorf("%s: %s, seharusnya %s", c.name, got, c.want)
		}
	}
	if got := search(Filter{Query: "futsal"}); got[0] != '6' {
		t.Errorf("futsal: %s", got)
	}
	// Vektor buatan model lain tidak pernah dibandingkan.
	s.Store.Embedder = "lain"
	if p, err := s.Store.Info(t.Context(), 2, "parkir", time.Now(),
		4); err != nil || len(p) != 0 {
		t.Errorf("%v %v", p, err)
	}
}

func TestFallbackSearch(t *testing.T) {
	s := newTest(t, &script{err: &llm.Error{Status: 503}})
	_, got := run(t, s, "", "parkir konser")
	if names(got) != "results" || got[0].data.([]Found)[0].ID != 2 {
		t.Fatalf("%v", got)
	}
	// Anggaran habis: model tidak dipanggil sama sekali.
	m := &script{}
	s.Model, s.Limits.Budget = m, 0
	_, got = run(t, s, "", "futsal")
	if names(got) != "results" || len(m.seen) != 0 {
		t.Fatalf("%s, %d panggilan", names(got), len(m.seen))
	}
}

func TestLimits(t *testing.T) {
	m := &script{steps: []llm.Answer{says("a"), says("b"), says("c")}}
	s := newTest(t, m)
	first, err := s.Begin(t.Context(), rina, "", "satu")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Begin(t.Context(), 1, "", "bersamaan"); !errors.Is(
		err, ErrBusy) {
		t.Fatalf("tempat hanya satu: %v", err)
	}
	first.Run(t.Context(), func(string, any) {})
	run(t, s, "", "dua")
	run(t, s, "", "tiga")
	if _, err := s.Begin(t.Context(), rina, "", "empat"); !errors.Is(
		err, ErrTooMany) {
		t.Fatal(err)
	}
	if _, err := s.Begin(t.Context(), 1, "", "orang lain"); err != nil {
		t.Fatal(err) // tempatnya dilepas setelah ErrTooMany
	}
}

// Pengguna menutup tab: model berhenti dan catatannya tetap tersimpan.
func TestStopped(t *testing.T) {
	s := newTest(t, &script{steps: []llm.Answer{says("Ada")}})
	turn, err := s.Begin(t.Context(), rina, "", "halo")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	turn.Run(ctx, func(name string, _ any) {
		if name == "text" {
			cancel()
		}
	})
	if got := row[string](t, s, `SELECT status FROM assistant_answers
		WHERE id = $1`, turn.ID); got != "stopped" {
		t.Fatal(got)
	}
}

func TestRateAndForget(t *testing.T) {
	s := newTest(t, &script{steps: []llm.Answer{says("Ada")}})
	turn, _ := run(t, s, "", "nomorku 0812, ada konser?")
	if err := s.Rate(t.Context(), 1, turn.ID, 1); !errors.Is(err,
		ErrNotFound) {
		t.Fatalf("orang lain boleh menilai: %v", err)
	}
	if err := s.Rate(t.Context(), rina, turn.ID, -1); err != nil {
		t.Fatal(err)
	}
	if err := s.Forget(t.Context(), rina, turn.Conversation); err != nil {
		t.Fatal(err)
	}
	if q := row[string](t, s, `SELECT question || answer
		FROM assistant_answers WHERE id = $1`, turn.ID); q != "" {
		t.Fatalf("masih tersimpan: %s", q)
	}
	_, err := s.Store.DB.Exec(t.Context(), `UPDATE assistant_answers
		SET created_at = now() - interval '31 days'`)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := s.Store.Expire(t.Context()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
}

// Perubahan yang terjadi selama vektor dihitung tidak tertimpa.
func TestIndexIgnoresStaleText(t *testing.T) {
	s := newTest(t, &script{})
	s.Store.Embed = func(ctx context.Context, texts ...string) ([][]float32,
		error) {
		_, err := s.Store.DB.Exec(ctx, `UPDATE events
			SET version = version + 1 WHERE id = 2`)
		if err != nil {
			return nil, err
		}
		return embedWords(ctx, texts...)
	}
	before := row[int](t, s, "SELECT max(id) FROM event_passages")
	if err := s.Store.Index(t.Context(), 2); err != nil {
		t.Fatal(err)
	}
	if n := row[int](t, s, `SELECT max(id) FROM event_passages`); n !=
		before {
		t.Fatal("teks lama masuk indeks")
	}
}

func TestPeriod(t *testing.T) {
	// 23.30 UTC tanggal 23 sudah pukul 06.30 WIB tanggal 24.
	now := time.Date(2026, 12, 23, 23, 30, 0, 0, time.UTC)
	from, to, ok := period("tomorrow", now)
	if !ok || when(from) != "Jumat, 25 Desember 2026 pukul 00.00 WIB" ||
		to.Sub(from) != 24*time.Hour {
		t.Fatal(when(from), when(to))
	}
	if _, _, ok := period("lusa", now); ok {
		t.Fatal("lusa diterima")
	}
}

func TestEvalCheck(t *testing.T) {
	q := Question{Must: []string{"boleh|bisa", "botol"},
		Not: []string{"kaca"}, Offer: 3}
	for answer, want := range map[string]string{
		"Boleh, dalam botol.": "", "Tidak.": "tidak memuat boleh|bisa",
		"Bisa, botol kaca.": "memuat kaca",
	} {
		if got := q.check(answer, []int{3}); got != want {
			t.Errorf("%s: %q", answer, got)
		}
	}
	if q.check("Boleh, dalam botol.", nil) == "" {
		t.Error("kartu yang hilang tidak ketahuan")
	}
}
