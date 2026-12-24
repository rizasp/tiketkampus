package web

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"tiketkampus/internal/observe"
)

const streamRoute = "GET /api/v1/events/{id}/ticket-types/stream"

// askRoute dan siaran stok mengatur batasnya sendiri, per kiriman.
const askRoute = "POST /api/v1/assistant/messages"

// patience adalah batas waktu mengerjakan satu request: jauh sebelum
// WriteTimeout (15 detik), sebab sesudah itu jawabannya tidak pernah
// sampai. Tanpa batas ini semua orang antre untuk basis data yang mati.
var patience = 10 * time.Second

// RequestIDFrom adalah trace ID request ini: satu nomor untuk halaman
// kesalahan, log, dan trace.
func RequestIDFrom(ctx context.Context) string {
	return observe.TraceID(ctx)
}

// observed mencatat satu request di tiga tempat: span, metrik, dan
// satu baris log. Ketiganya memakai pola rute, bukan path yang
// diketik pengirim: "/events/{id}" satu nama, "/events/7" tak terhingga.
func (a *App) observed(mux *http.ServeMux) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter,
			r *http.Request) {
			start := time.Now()
			_, route := mux.Handler(r)
			if route == "" {
				route = "tidak dikenal"
			}
			// traceparent dari luar sengaja diabaikan: siapa pun dapat
			// mengirimnya dan memaksa semua request-nya direkam.
			ctx, span := observe.Start(r.Context(), route,
				trace.WithSpanKind(trace.SpanKindServer),
				trace.WithAttributes(attribute.String("http.route", route)))
			w.Header().Set("X-Request-Id", RequestIDFrom(ctx))
			rec := &statusRecorder{ResponseWriter: w}
			if route != streamRoute { // siaran memang berjam-jam
				observe.InFlight.Inc()
			}
			work, cancel := ctx, func() {}
			if route != streamRoute && route != askRoute {
				work, cancel = context.WithTimeout(ctx, patience)
			}
			next.ServeHTTP(rec, r.WithContext(work))
			cancel()

			dur, code := time.Since(start), rec.code(r)
			if route != streamRoute {
				observe.InFlight.Dec()
				observe.Requests.WithLabelValues(route,
					strconv.Itoa(code)).Observe(dur.Seconds())
			}
			span.SetAttributes(
				attribute.Int("http.response.status_code", code))
			var failed error
			if code >= 500 {
				failed = errStatus(code)
			}
			observe.End(span, failed)
			// Alamat IP-nya ikut: tanpa itu, request yang berhasil tidak
			// dapat dihubungkan dengan penyerangnya ketika ada kebocoran.
			a.Log.InfoContext(ctx, "request", "method", r.Method,
				"path", r.URL.Path, "route", route, "ip", a.clientIP(r),
				"status", code, "bytes", rec.bytes,
				"dur_ms", float64(dur.Microseconds())/1000)
		})
	}
}

type errStatus int

func (e errStatus) Error() string {
	return "status " + strconv.Itoa(int(e))
}

// code adalah status yang dihitung. 499 (kebiasaan dari nginx) berarti
// pengunjungnya pergi sebelum dijawab: bukan keberhasilan, tetapi juga
// bukan kesalahan server.
func (s *statusRecorder) code(r *http.Request) int {
	switch {
	case r.Context().Err() != nil:
		return 499
	case s.status == 0:
		return http.StatusOK
	}
	return s.status
}
