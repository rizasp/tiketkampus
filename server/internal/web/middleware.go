package web

import (
	"context"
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
					log.ErrorContext(r.Context(), "panic", "err", err)
					writeProblem(w, r, pServer, "")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// patience adalah waktu paling lama untuk mengerjakan satu request:
// sebelum WriteTimeout (15 detik), supaya penolakannya masih terkirim.
const patience = 10 * time.Second

// Deadline memberi setiap request batas waktu lewat context. Tanpa itu,
// request ikut menunggu selama basis data tidak menjawab.
func Deadline(d time.Duration) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter,
			r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			ctx = context.WithValue(ctx, unlimitedKey{}, r.Context())
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

type unlimitedKey struct{}

// withoutDeadline dipanggil tepat sebelum respons mengalir, yang boleh
// lebih lama daripada Deadline. Context-nya kembali ke yang semula, dan
// tetap selesai bila pengunjungnya pergi. Nilai dari middleware setelah
// Deadline, misalnya pengguna, tidak terbawa.
func withoutDeadline(r *http.Request) *http.Request {
	if ctx, ok := r.Context().Value(unlimitedKey{}).(context.Context); ok {
		return r.WithContext(ctx)
	}
	return r
}
