// Package assistant menjawab pertanyaan tentang acara dengan model
// bahasa. Model hanya membaca data publik; ia tidak dapat memesan.
package assistant

import (
	"context"
	_ "embed"
	"log/slog"
	"strings"
	"time"

	"tiketkampus/internal/llm"
)

//go:embed prompt.txt
var systemPrompt string

// PromptVersion dinaikkan setiap prompt.txt atau penjelasan alat
// berubah, supaya penilaian pengguna dapat dipisahkan per versi.
const PromptVersion = 2

const (
	MaxQuestion = 500 // karakter
	maxAnswer   = 400 // token per langkah
	maxSteps    = 5   // panggilan model per pertanyaan
	maxInput    = 8000
	timeout     = 90 * time.Second
)

// Price adalah harga satu token dalam nanodolar (Subbab 16.8).
type Price struct{ Input, Cached, Output int64 }

func (p Price) cost(u llm.Usage) int64 {
	return int64(u.Input-u.Cached)*p.Input +
		int64(u.Cached)*p.Cached + int64(u.Output)*p.Output
}

// ceiling dipesan sebelum menjawab dan diganti biaya sebenarnya.
func (p Price) ceiling() int64 {
	return maxSteps * (maxInput*p.Input + maxAnswer*p.Output)
}

type Service struct {
	Store   *Store
	Model   llm.Model
	Name    string // nama model, dicatat di setiap jawaban
	Price   Price
	Limits  Limits
	Closing context.Context // selesai saat server dimatikan
	Now     func() time.Time
	Log     *slog.Logger
	slots   chan struct{}
}

// New membatasi jumlah jawaban yang ditulis bersamaan.
func New(s Service) *Service {
	s.slots = make(chan struct{}, s.Limits.Parallel)
	return &s
}

// Exchange adalah satu pertanyaan dan jawabannya di percakapan lalu.
type Exchange struct{ Question, Answer string }

type Reply struct {
	Text    string
	Sources []Source
	Usage   llm.Usage
	Cut     bool // jawabannya mencapai batas panjang
}

// Answer menjalankan satu putaran tanya jawab. Peristiwa untuk
// pengguna dikirim lewat emit; pemakaian token selalu dilaporkan.
func (s *Service) Answer(ctx context.Context, history []Exchange,
	question string, emit func(name string, data any)) (Reply, error) {
	msgs := []llm.Message{{Role: "system", Content: systemPrompt}}
	for _, x := range history {
		msgs = append(msgs,
			llm.Message{Role: "user", Content: x.Question},
			llm.Message{Role: "assistant", Content: x.Answer})
	}
	now := s.Now()
	// Waktu ditulis di pesan terakhir: awal prompt tetap sama untuk
	// semua orang, sehingga dapat dipakai ulang dari cache penyedia.
	msgs = append(msgs, llm.Message{Role: "user",
		Content: "(Sekarang " + when(now) + ")\n" + question})

	ss := &session{Service: s, emit: emit, now: now}
	a, err := llm.Loop(ctx, s.Model, llm.Request{Messages: msgs,
		MaxTokens: maxAnswer}, ss.tools(), maxSteps,
		func(text string) { emit("text", text) })
	return Reply{Text: strings.TrimSpace(a.Content), Usage: a.Usage,
		Sources: ss.cited(a.Content), Cut: a.Stop == "length"}, err
}

// cited hanya menyebut acara yang judulnya benar-benar ada di jawaban.
func (s *session) cited(answer string) []Source {
	out := []Source{}
	low := strings.ToLower(answer)
	for _, x := range s.seen {
		if strings.Contains(low, strings.ToLower(x.Title)) {
			out = append(out, x)
		}
	}
	return out
}
