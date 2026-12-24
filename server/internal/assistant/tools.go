package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"tiketkampus/internal/llm"
)

// session mencatat yang terjadi selama satu pertanyaan dijawab. Alat
// hanya dapat membaca data publik dan mengirim kartu tawaran.
type session struct {
	*Service
	emit   func(name string, data any)
	now    time.Time
	seen   []Source // acara yang muncul di hasil alat
	offers int
}

// Source adalah acara yang datanya dipakai di dalam jawaban.
type Source struct {
	EventID int    `json:"event_id"`
	Title   string `json:"title"`
}

func (s *session) saw(id int, title string) {
	for _, x := range s.seen {
		if x.EventID == id {
			return
		}
	}
	s.seen = append(s.seen, Source{id, title})
}

func (s *session) tools() []llm.Func {
	return []llm.Func{
		{Tool: llm.Tool{Name: "search_events",
			Description: "Mencari acara mendatang beserta jadwal, " +
				"tempat, harga, dan sisa tiketnya. Hasil diurutkan dari " +
				"yang paling mirip dengan topic; yang di bawah mungkin " +
				"tidak relevan.",
			Parameters: json.RawMessage(`{"type": "object",
				"properties": {
					"topic": {"type": "string", "description":
						"jenis atau tema acara, mis. konser musik"},
					"when": {"type": "string", "enum": ["any", "today",
						"tomorrow", "week", "month"], "description":
						"isi HANYA bila pengguna menyebut waktu"},
					"max_price": {"type": "integer",
						"description": "harga tertinggi, rupiah; 0 = gratis"},
					"available": {"type": "boolean", "description":
						"true: hanya yang tiketnya masih ada"}}}`)},
			Call: s.searchEvents},
		{Tool: llm.Tool{Name: "search_info",
			Description: "Mencari keterangan dari panitia tentang acara: " +
				"makanan, parkir, sertifikat, pakaian, akses kursi roda, " +
				"pengembalian uang, dan sebagainya.",
			Parameters: json.RawMessage(`{"type": "object",
				"properties": {
					"question": {"type": "string"},
					"event_title": {"type": "string", "description":
						"judul acaranya, bila disebut pengguna"}},
				"required": ["question"]}`)},
			Call: s.searchInfo},
		{Tool: llm.Tool{Name: "propose_order",
			Description: "Menampilkan kartu tawaran tiket. Tidak memesan. " +
				"Panggil hanya bila pengguna ingin membeli, dengan " +
				"ticket_type_id dari search_events.",
			Parameters: json.RawMessage(`{"type": "object",
				"properties": {
					"ticket_type_id": {"type": "integer"},
					"quantity": {"type": "integer",
						"minimum": 1, "maximum": 4}},
				"required": ["ticket_type_id", "quantity"]}`)},
			Call: s.proposeOrder},
	}
}

// period menghitung tanggal di sini, bukan di model: model bahasa
// sering keliru menghitung hari.
func period(when string, now time.Time) (from, to time.Time, ok bool) {
	y, m, d := now.In(wib).Date()
	day := func(n int) time.Time {
		return time.Date(y, m, d+n, 0, 0, 0, 0, wib)
	}
	switch when {
	case "", "any":
		return now, day(3650), true
	case "today":
		return now, day(1), true
	case "tomorrow":
		return day(1), day(2), true
	case "week":
		return now, day(8), true
	case "month":
		return now, day(31), true
	}
	return now, now, false
}

// seenEvent adalah bentuk acara untuk model: waktunya sudah berupa
// teks, sehingga tidak perlu dihitung dari UTC.
type seenEvent struct {
	Found
	StartsAt string `json:"starts_at"`
}

func (s *session) searchEvents(ctx context.Context,
	raw json.RawMessage) (any, error) {
	in, err := llm.Args[struct {
		Topic     string `json:"topic"`
		When      string `json:"when"`
		MaxPrice  *int   `json:"max_price"`
		Available bool   `json:"available"`
	}](raw)
	if err != nil {
		return nil, err
	}
	from, to, ok := period(in.When, s.now)
	if !ok {
		return nil, llm.ToolError("when tidak dikenal")
	}
	s.emit("status", "events")
	filter := Filter{Query: clip(in.Topic), From: from, To: to,
		MaxPrice: in.MaxPrice, AvailableOnly: in.Available}
	found, err := s.Store.Events(ctx, filter, 5)
	note := ""
	if err == nil && len(found) == 0 && in.When != "any" {
		// Daftar kosong membuat model berhenti mencari. Beri ia
		// acara di waktu lain, dengan keterangan yang jelas.
		_, filter.To, _ = period("any", s.now)
		filter.From = s.now
		found, err = s.Store.Events(ctx, filter, 3)
		note = "Tidak ada yang cocok pada waktu itu. " +
			"Acara berikut ada di waktu lain."
	}
	if err != nil {
		return nil, err
	}
	out := make([]seenEvent, len(found))
	for i, f := range found {
		s.saw(f.ID, f.Title)
		out[i] = seenEvent{f, when(f.StartsAt)}
	}
	return map[string]any{"events": out, "note": note}, nil
}

func (s *session) searchInfo(ctx context.Context,
	raw json.RawMessage) (any, error) {
	in, err := llm.Args[struct {
		Question string `json:"question"`
		Event    string `json:"event_title"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Question) == "" {
		return nil, llm.ToolError("question tidak boleh kosong")
	}
	s.emit("status", "info")
	id, out := 0, map[string]any{}
	if in.Event != "" { // judul yang tidak persis pun ketemu
		e, err := s.Store.Events(ctx, Filter{Query: clip(in.Event),
			From: s.now, To: s.now.AddDate(10, 0, 0)}, 1)
		if err != nil {
			return nil, err
		}
		if len(e) == 1 { // jadwalnya ikut, untuk "mulai jam berapa?"
			id = e[0].ID
			out["event"] = seenEvent{e[0], when(e[0].StartsAt)}
		}
	}
	found, err := s.Store.Info(ctx, id, clip(in.Question), s.now, 4)
	if err != nil {
		return nil, err
	}
	for _, p := range found {
		s.saw(p.EventID, p.EventTitle)
	}
	out["info"] = found
	return out, nil
}

func (s *session) proposeOrder(ctx context.Context,
	raw json.RawMessage) (any, error) {
	in, err := llm.Args[struct {
		TicketTypeID int `json:"ticket_type_id"`
		Quantity     int `json:"quantity"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if in.Quantity < 1 || in.Quantity > 4 {
		return nil, llm.ToolError("quantity harus 1 sampai 4")
	}
	o, err := s.Store.Offer(ctx, in.TicketTypeID, s.now)
	switch {
	case errors.Is(err, errNoOffer):
		return nil, llm.ToolError("ticket_type_id tidak dijual; " +
			"ambil dari search_events")
	case err != nil:
		return nil, err
	case o.Left < in.Quantity:
		return nil, llm.ToolError(fmt.Sprintf("tinggal %d tiket", o.Left))
	case s.offers == 3:
		return nil, llm.ToolError("sudah ada tiga tawaran")
	}
	s.offers++
	o.Quantity = in.Quantity
	s.saw(o.EventID, o.EventTitle)
	s.emit("offer", o)
	return map[string]string{"status": "Kartu tawaran tampil. Belum ada " +
		"pesanan; minta pengguna menekan tombol di kartunya."}, nil
}

// clip membatasi teks buatan model yang dikirim ke model embedding.
func clip(s string) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 200 {
		return string(r[:200])
	}
	return s
}

var wib = time.FixedZone("WIB", 7*60*60)

var (
	days = [...]string{"Minggu", "Senin", "Selasa", "Rabu", "Kamis",
		"Jumat", "Sabtu"}
	months = [...]string{"Januari", "Februari", "Maret", "April", "Mei",
		"Juni", "Juli", "Agustus", "September", "Oktober", "November",
		"Desember"}
)

func when(t time.Time) string {
	t = t.In(wib)
	return fmt.Sprintf("%s, %d %s %d pukul %02d.%02d WIB",
		days[t.Weekday()], t.Day(), months[t.Month()-1], t.Year(),
		t.Hour(), t.Minute())
}
