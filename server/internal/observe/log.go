package observe

import (
	"context"
	"log/slog"
	"os"
)

// NewLog membuat logger yang sama untuk semua layanan: JSON di produksi,
// data pribadi disamarkan, dan nomor trace di setiap baris.
func NewLog(production bool) *slog.Logger {
	opts := &slog.HandlerOptions{ReplaceAttr: MaskAttr}
	var h slog.Handler = slog.NewTextHandler(os.Stdout, opts)
	if production {
		h = slog.NewJSONHandler(os.Stdout, opts) // mudah diolah mesin
	}
	return slog.New(LogHandler{Handler: h})
}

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
