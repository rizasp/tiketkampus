package web

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"time"
)

// Middleware membungkus sebuah handler dan menghasilkan handler baru.
type Middleware func(http.Handler) http.Handler

// Chain memasang middleware sehingga mws[0] menjadi lapisan terluar.
func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

type ctxKey struct{}

// RequestID memberi setiap request sebuah ID acak dan mengirimkannya
// kembali di header respons agar mudah dicari di log.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := make([]byte, 8)
		_, _ = rand.Read(b) // sejak Go 1.24 tidak pernah gagal
		id := hex.EncodeToString(b)
		w.Header().Set("X-Request-Id", id)
		ctx := context.WithValue(r.Context(), ctxKey{}, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestIDFrom mengambil ID dari context; kosong bila tidak ada.
func RequestIDFrom(ctx context.Context) string {
	id, _ := ctx.Value(ctxKey{}).(string)
	return id
}

// statusRecorder mencatat kode status dan ukuran respons.
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += n
	return n, err
}

// Unwrap memberi http.ResponseController akses ke writer asli.
func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

// Logging mencatat satu baris log terstruktur untuk setiap request.
// Alamat IP-nya ikut: tanpa itu, request yang berhasil tidak dapat
// dihubungkan dengan penyerangnya ketika ada kebocoran.
func Logging(log *slog.Logger, ip func(*http.Request) string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter,
			r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			log.Info("request",
				"id", RequestIDFrom(r.Context()),
				"method", r.Method,
				"path", r.URL.Path,
				"ip", ip(r),
				"status", rec.status,
				"bytes", rec.bytes,
				"dur", time.Since(start).Round(time.Microsecond))
		})
	}
}

// Recover mengubah panic di handler menjadi respons 500
// sehingga satu bug tidak memutus koneksi tanpa penjelasan.
func Recover(log *slog.Logger) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter,
			r *http.Request) {
			defer func() {
				if err := recover(); err != nil {
					if err == http.ErrAbortHandler {
						panic(err) // sinyal khusus: biarkan lewat
					}
					log.Error("panic", "id", RequestIDFrom(r.Context()),
						"err", err)
					writeProblem(w, r, pServer, "")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
