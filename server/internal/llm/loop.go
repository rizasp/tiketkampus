package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Model dipenuhi oleh Client, dan oleh model tiruan di dalam test.
type Model interface {
	Stream(ctx context.Context, r Request,
		onText func(string)) (Answer, error)
}

// Func adalah alat beserta kode yang menjalankannya. Hasilnya dikirim
// ke model sebagai JSON.
type Func struct {
	Tool
	Call func(ctx context.Context, args json.RawMessage) (any, error)
}

// ToolError adalah kesalahan yang boleh dibaca model, agar ia dapat
// memperbaiki argumennya. Kesalahan lain menghentikan percakapan.
type ToolError string

func (e ToolError) Error() string { return string(e) }

// ErrSteps berarti model terus memanggil alat tanpa pernah menjawab.
var ErrSteps = errors.New("terlalu banyak langkah")

// Loop memanggil model sampai ia berhenti meminta alat, paling banyak
// steps kali. Usage di hasilnya adalah jumlah dari semua langkah.
func Loop(ctx context.Context, m Model, r Request, funcs []Func,
	steps int, onText func(string)) (Answer, error) {
	for _, f := range funcs {
		r.Tools = append(r.Tools, f.Tool)
	}
	var total Usage
	for range steps {
		a, err := m.Stream(ctx, r, onText)
		total.Input += a.Usage.Input
		total.Cached += a.Usage.Cached
		total.Output += a.Usage.Output
		a.Usage = total
		if err != nil || len(a.ToolCalls) == 0 {
			return a, err
		}
		if a.Stop != "tool_calls" { // argumennya mungkin terpotong
			return a, fmt.Errorf("berhenti di tengah: %s", a.Stop)
		}
		r.Messages = append(r.Messages, a.Message)
		for _, call := range a.ToolCalls {
			result, err := run(ctx, funcs, call)
			if err != nil {
				return a, err
			}
			r.Messages = append(r.Messages, Message{Role: "tool",
				ToolCallID: call.ID, Content: result})
		}
	}
	return Answer{Usage: total}, ErrSteps
}

func run(ctx context.Context, funcs []Func, call ToolCall) (string,
	error) {
	var out any
	err := error(ToolError("alat tidak dikenal"))
	for _, f := range funcs {
		if f.Name == call.Function.Name {
			out, err = f.Call(ctx,
				json.RawMessage(call.Function.Arguments))
			break
		}
	}
	var te ToolError
	if errors.As(err, &te) {
		out, err = map[string]string{"error": string(te)}, nil
	}
	if err != nil {
		return "", fmt.Errorf("alat %s: %w", call.Function.Name, err)
	}
	b, err := json.Marshal(out)
	return string(b), err
}

// Args membuka argumen buatan model. JSON yang rusak dikembalikan
// kepada model sebagai ToolError.
func Args[T any](raw json.RawMessage) (T, error) {
	var args T
	if err := json.Unmarshal(raw, &args); err != nil {
		return args, ToolError("argumen tidak sah: " + err.Error())
	}
	return args, nil
}
