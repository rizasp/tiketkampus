package web

import (
	"log/slog"
	"net/http"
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
