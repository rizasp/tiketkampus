package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// serve menjalankan penyedia tiruan dan klien yang menunjuk kepadanya.
func serve(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &Client{BaseURL: srv.URL, Key: "k", Model: "m"}
}

var hello = Request{Messages: []Message{{Role: "user", Content: "Hai"}},
	MaxTokens: 10}

func TestAskRetries(t *testing.T) {
	tries := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		tries++
		if r.Header.Get("Authorization") != "Bearer k" {
			t.Error("kunci tidak dikirim")
		}
		if tries == 1 {
			w.Header().Set("Retry-After", "1")
			http.Error(w, "penuh", http.StatusTooManyRequests)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant",
			"content":"Halo"},"finish_reason":"stop"}],"usage":{
			"prompt_tokens":9,"completion_tokens":2,
			"prompt_tokens_details":{"cached_tokens":4}}}`)
	})
	a, err := c.Ask(t.Context(), hello)
	if err != nil || a.Content != "Halo" || tries != 2 ||
		a.Usage != (Usage{9, 4, 2}) {
		t.Errorf("%+v %v, %d percobaan", a, err, tries)
	}
}

func TestNoUselessRetry(t *testing.T) {
	tries := 0
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		tries++
		if tries > 1 {
			w.Header().Set("Retry-After", "60")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		http.Error(w, "kunci salah", http.StatusUnauthorized)
	})
	var e *Error
	if _, err := c.Ask(t.Context(), hello); !errors.As(err, &e) ||
		e.Status != 401 || tries != 1 {
		t.Errorf("401 diulang: %v, %d percobaan", err, tries)
	}
	// Retry-After melewati batas waktu kita: jangan menunggu sia-sia.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := time.Now()
	_, err := c.Ask(ctx, hello)
	if !errors.As(err, &e) || time.Since(start) > time.Second {
		t.Errorf("menunggu %v: %v", time.Since(start), err)
	}
}

func TestStreamJoinsParts(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Stream bool }
		json.NewDecoder(r.Body).Decode(&body)
		if !body.Stream {
			t.Error("stream tidak diminta")
		}
		for _, d := range []string{
			`{"choices":[{"delta":{"content":"Se"}}]}`,
			`{"choices":[{"delta":{"content":"bentar."}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"a",
				"function":{"name":"cari","arguments":"{\"q\""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,
				"function":{"arguments":":\"go\"}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`{"choices":[],"usage":{"prompt_tokens":7,
				"completion_tokens":5}}`, `[DONE]`} {
			io.WriteString(w, "data: "+
				strings.ReplaceAll(d, "\n", "")+"\n\n")
		}
	})
	var parts []string
	a, err := c.Stream(t.Context(), hello,
		func(s string) { parts = append(parts, s) })
	if err != nil || a.Content != "Sebentar." || len(parts) != 2 ||
		a.Stop != "tool_calls" || a.Usage.Output != 5 {
		t.Errorf("%+v %v %q", a, err, parts)
	}
	if len(a.ToolCalls) != 1 || a.ToolCalls[0].ID != "a" ||
		a.ToolCalls[0].Function.Arguments != `{"q":"go"}` {
		t.Errorf("panggilan alat: %+v", a.ToolCalls)
	}
}

func TestStreamCut(t *testing.T) {
	c := serve(t, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w,
			`data: {"choices":[{"delta":{"content":"Sepa"}}]}`+"\n\n")
	})
	a, err := c.Stream(t.Context(), hello, func(string) {})
	if !errors.Is(err, ErrCut) || a.Content != "Sepa" {
		t.Errorf("%q %v", a.Content, err)
	}
}
