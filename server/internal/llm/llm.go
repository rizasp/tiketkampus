// Package llm memanggil model bahasa lewat protokol Chat Completions,
// yang dikenal Ollama, llama.cpp, vLLM, dan banyak penyedia komersial.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

type Message struct {
	Role       string     `json:"role"` // system, user, assistant, tool
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	// Original adalah bentuk asli dari penyedia yang memintanya dikirim
	// kembali utuh. Client di paket ini tidak memerlukannya.
	Original any `json:"-"`
}

// ToolCall adalah permintaan model agar program menjalankan sesuatu.
// Arguments berisi JSON buatan model, jadi belum tentu benar.
type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Tool menjelaskan sebuah fungsi kepada model.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"` // JSON Schema
}

type Request struct {
	Messages  []Message
	Tools     []Tool
	Schema    json.RawMessage // bila diisi, jawaban berupa JSON
	MaxTokens int             // batas panjang jawaban; wajib
}

type Usage struct {
	Input  int // token yang dibaca, termasuk yang dari cache
	Cached int // bagian Input yang diambil dari cache penyedia
	Output int // token yang ditulis
}

type Answer struct {
	Message
	Usage Usage
	Stop  string // stop, length, tool_calls, content_filter
}

type Client struct {
	BaseURL string // mis. http://localhost:11434/v1
	Key     string // rahasia; kosong untuk model lokal
	Model   string
	Effort  string // reasoning_effort; kosong = bawaan model
	HTTP    *http.Client
}

// Error adalah jawaban selain 200 dari penyedia.
type Error struct {
	Status int
	After  time.Duration // dari Retry-After; 0 bila tidak ada
	Text   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("model menjawab %d: %s", e.Status, e.Text)
}

// Temporary melaporkan apakah mengulang ada gunanya.
func Temporary(err error) bool {
	var e *Error
	if errors.As(err, &e) {
		return e.Status == 408 || e.Status == 429 || e.Status >= 500
	}
	return err != nil && !errors.Is(err, context.Canceled)
}

type wireTool struct {
	Type     string `json:"type"`
	Function Tool   `json:"function"`
}

func (c *Client) body(r Request, stream bool) map[string]any {
	b := map[string]any{"model": c.Model, "messages": r.Messages,
		"max_completion_tokens": r.MaxTokens}
	if c.Effort != "" {
		b["reasoning_effort"] = c.Effort
	}
	if len(r.Tools) > 0 {
		tools := make([]wireTool, len(r.Tools))
		for i, t := range r.Tools {
			tools[i] = wireTool{"function", t}
		}
		b["tools"] = tools
	}
	if r.Schema != nil {
		b["response_format"] = map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "jawaban",
				"strict": true, "schema": r.Schema}}
	}
	if stream {
		b["stream"] = true
		b["stream_options"] = map[string]any{"include_usage": true}
	}
	return b
}

// post mengirim satu request dan mengulanginya paling banyak dua kali
// bila kegagalannya sementara. Setelah post berhasil, badan respons
// belum dibaca; kegagalan sesudahnya tidak diulang.
func (c *Client) post(ctx context.Context, path string,
	body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		res, err := c.once(ctx, path, data)
		if err == nil || try == 2 || !Temporary(err) || ctx.Err() != nil {
			return res, err
		}
		wait := time.Second << try
		var e *Error
		if errors.As(err, &e) && e.After > 0 {
			wait = e.After
		}
		// Lebih baik gagal sekarang daripada melewati batas waktu.
		if d, ok := ctx.Deadline(); ok && time.Until(d) < wait {
			return nil, err
		}
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (c *Client) once(ctx context.Context, path string,
	data []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", c.BaseURL+path,
		bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	res, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusOK {
		return res, nil
	}
	defer res.Body.Close()
	text, _ := io.ReadAll(io.LimitReader(res.Body, 500))
	secs, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	return nil, &Error{Status: res.StatusCode, Text: string(text),
		After: time.Duration(secs) * time.Second}
}

type wireUsage struct {
	Prompt     int `json:"prompt_tokens"`
	Completion int `json:"completion_tokens"`
	Details    struct {
		Cached int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (u wireUsage) usage() Usage {
	return Usage{u.Prompt, u.Details.Cached, u.Completion}
}

// Ask mengirim percakapan dan menunggu jawaban lengkapnya.
func (c *Client) Ask(ctx context.Context, r Request) (Answer, error) {
	res, err := c.post(ctx, "/chat/completions", c.body(r, false))
	if err != nil {
		return Answer{}, err
	}
	defer res.Body.Close()
	var out struct {
		Choices []struct {
			Message Message `json:"message"`
			Finish  string  `json:"finish_reason"`
		} `json:"choices"`
		Usage wireUsage `json:"usage"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return Answer{}, err
	}
	if len(out.Choices) == 0 {
		return Answer{}, errors.New("model tidak memberi jawaban")
	}
	first := out.Choices[0]
	return Answer{first.Message, out.Usage.usage(), first.Finish}, nil
}

// Embed mengubah setiap teks menjadi vektor, dalam urutan yang sama.
func (c *Client) Embed(ctx context.Context,
	texts ...string) ([][]float32, error) {
	res, err := c.post(ctx, "/embeddings",
		map[string]any{"model": c.Model, "input": texts})
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(texts) {
		return nil, fmt.Errorf("%d vektor untuk %d teks",
			len(out.Data), len(texts))
	}
	vectors := make([][]float32, len(texts))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(texts) {
			return nil, errors.New("indeks vektor di luar batas")
		}
		vectors[d.Index] = d.Embedding
	}
	return vectors, nil
}
