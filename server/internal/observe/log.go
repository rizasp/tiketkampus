package observe

import (
	"context"
	"log/slog"
)

// LogHandler menambahkan trace_id ke setiap baris log yang ditulis
// dengan context (InfoContext, ErrorContext, dan seterusnya).
type LogHandler struct{ slog.Handler }

func (h LogHandler) Handle(ctx context.Context, r slog.Record) error {
	if id := TraceID(ctx); id != "" {
		r.AddAttrs(slog.String("trace_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs dan WithGroup harus membungkus lagi. Tanpa keduanya,
// log.With(...) menghasilkan logger yang diam-diam tidak memakai kita.
func (h LogHandler) WithAttrs(as []slog.Attr) slog.Handler {
	return LogHandler{h.Handler.WithAttrs(as)}
}

func (h LogHandler) WithGroup(name string) slog.Handler {
	return LogHandler{h.Handler.WithGroup(name)}
}
