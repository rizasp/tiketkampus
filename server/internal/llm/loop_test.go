package llm

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// script menjawab sesuai daftar, dan mencatat yang dikirim kepadanya.
type script struct {
	answers []Answer
	sent    []Request
}

func (s *script) Stream(_ context.Context, r Request,
	onText func(string)) (Answer, error) {
	s.sent = append(s.sent, r)
	a := s.answers[min(len(s.sent), len(s.answers))-1]
	onText(a.Content)
	return a, nil
}

func calls(name, args string) Answer {
	c := ToolCall{ID: "1", Type: "function"}
	c.Function.Name, c.Function.Arguments = name, args
	return Answer{Message: Message{Role: "assistant",
		ToolCalls: []ToolCall{c}}, Stop: "tool_calls",
		Usage: Usage{Input: 10, Output: 5}}
}

var double = Func{Tool{Name: "gandakan"}, func(_ context.Context,
	raw json.RawMessage) (any, error) {
	in, err := Args[struct{ N int }](raw)
	if in.N < 0 {
		return nil, errors.New("basis data mati")
	}
	return in.N * 2, err
}}

func TestLoop(t *testing.T) {
	done := Answer{Message: Message{Content: "42"}, Stop: "stop",
		Usage: Usage{Input: 20, Output: 1}}
	for _, tc := range []struct {
		name   string
		call   Answer
		result string // yang dibaca model pada langkah kedua
	}{
		{"berhasil", calls("gandakan", `{"n":21}`), "42"},
		{"argumen rusak", calls("gandakan", `{"n":"dua"}`), "tidak sah"},
		{"alat karangan", calls("hapus_semua", `{}`), "tidak dikenal"},
	} {
		m := &script{answers: []Answer{tc.call, done}}
		a, err := Loop(t.Context(), m, Request{}, []Func{double}, 4,
			func(string) {})
		if err != nil || a.Content != "42" ||
			a.Usage != (Usage{Input: 30, Output: 6}) {
			t.Fatalf("%s: %+v %v", tc.name, a, err)
		}
		got := m.sent[1].Messages[1]
		if got.Role != "tool" || got.ToolCallID != "1" ||
			!strings.Contains(got.Content, tc.result) {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

func TestLoopStops(t *testing.T) {
	m := &script{answers: []Answer{calls("gandakan", `{"n":1}`)}}
	_, err := Loop(t.Context(), m, Request{}, []Func{double}, 4,
		func(string) {})
	if !errors.Is(err, ErrSteps) || len(m.sent) != 4 {
		t.Errorf("%v setelah %d langkah", err, len(m.sent))
	}
	m = &script{answers: []Answer{calls("gandakan", `{"n":-1}`)}}
	_, err = Loop(t.Context(), m, Request{}, []Func{double}, 4,
		func(string) {})
	if err == nil || len(m.sent) != 1 {
		t.Errorf("kesalahan server sampai ke model: %v", err)
	}
}
