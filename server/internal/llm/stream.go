package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// ErrCut berarti aliran putus sebelum model selesai.
var ErrCut = errors.New("jawaban model terputus")

// Stream seperti Ask, tetapi memanggil onText untuk setiap potongan
// teks begitu tiba. Membatalkan ctx menghentikan model.
func (c *Client) Stream(ctx context.Context, r Request,
	onText func(string)) (Answer, error) {
	res, err := c.post(ctx, "/chat/completions", c.body(r, true))
	if err != nil {
		return Answer{}, err
	}
	defer res.Body.Close()

	var a Answer
	a.Role = "assistant"
	var text strings.Builder
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue // baris kosong, komentar, atau nama event
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		if err := a.add(data, func(s string) {
			text.WriteString(s)
			onText(s)
		}); err != nil {
			return a, err
		}
	}
	a.Content = text.String()
	if err := lines.Err(); err != nil {
		return a, err
	}
	if a.Stop == "" {
		return a, ErrCut
	}
	return a, nil
}

type wireChunk struct {
	Choices []struct {
		Delta struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Index int `json:"index"`
				ToolCall
			} `json:"tool_calls"`
		} `json:"delta"`
		Finish string `json:"finish_reason"`
	} `json:"choices"`
	Usage *wireUsage      `json:"usage"`
	Error json.RawMessage `json:"error"` // gagal setelah status 200
}

// add menggabungkan satu potongan. Argumen alat juga datang sepotong-
// sepotong; index menunjukkan milik panggilan yang mana.
func (a *Answer) add(data string, onText func(string)) error {
	var chunk wireChunk
	if err := json.Unmarshal([]byte(data), &chunk); err != nil {
		return err
	}
	if chunk.Error != nil {
		return &Error{Status: 500, Text: string(chunk.Error)}
	}
	if chunk.Usage != nil {
		a.Usage = chunk.Usage.usage()
	}
	if len(chunk.Choices) == 0 {
		return nil // potongan terakhir hanya berisi usage
	}
	c := chunk.Choices[0]
	if c.Finish != "" {
		a.Stop = c.Finish
	}
	if c.Delta.Content != "" {
		onText(c.Delta.Content)
	}
	for _, part := range c.Delta.ToolCalls {
		if part.Index < 0 || part.Index > len(a.ToolCalls) {
			return errors.New("urutan panggilan alat rusak")
		}
		if part.Index == len(a.ToolCalls) {
			a.ToolCalls = append(a.ToolCalls, ToolCall{Type: "function"})
		}
		call := &a.ToolCalls[part.Index]
		if part.ID != "" {
			call.ID = part.ID
		}
		call.Function.Name += part.Function.Name
		call.Function.Arguments += part.Function.Arguments
	}
	return nil
}
