// Package web adalah lapisan HTTP: rute, handler, middleware, template.
package web

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"os"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/auth"
	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/stock"
	"tiketkampus/internal/visits"
)

//go:embed templates/*.html static openapi.yaml docs.html
var assets embed.FS

// App menyatukan dependensi yang dibutuhkan handler.
type App struct {
	Events      *event.Service
	Orders      *order.Service
	Auth        *auth.Service
	Posters     PosterStore        // nil = fitur poster dimatikan
	Dashboard   http.Handler       // endpoint GraphQL; nil = dimatikan
	Stock       *stock.Hub         // nil = siaran stok dimatikan
	Push        PushService        // nil = pengingat dimatikan
	Assistant   *assistant.Service // nil = asisten dimatikan
	Privacy     PrivacyStore
	Payment     PaymentPage     // nil = pembayaran dimatikan
	Gate        GateService     // nil = pintu masuk dimatikan
	Limiter     *RateLimiter    // nil = tanpa batas laju
	Guests      *RateLimiter    // per alamat IP, untuk tamu; nil = tanpa
	CORSOrigins []string        // origin lain yang boleh memanggil API
	BaseURL     string          // alamat publik untuk canonical
	Index       bool            // boleh muncul di mesin pencari
	Visits      *visits.Counter // nil = kunjungan tidak dihitung
	FilesOrigin string          // origin poster untuk CSP, atau ""
	// SecurityContact ditulis di security.txt, mis. mailto:...
	SecurityContact string
	PrivacyContact  string // email di /privasi
	Log             *slog.Logger
	WebDir          string // bila tidak kosong, disajikan di /app/
	SecureCookie    bool   // true di produksi (HTTPS)
	BehindProxy     bool   // alamat klien dibaca dari X-Forwarded-For
}

// PaymentPage meminta alamat halaman bayar kepada layanan pembayaran.
type PaymentPage interface {
	Page(ctx context.Context, orderID, amount int, back string) (
		string, error)
}

// Handler merakit semua rute dan membungkusnya dengan middleware.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	staff := []auth.Role{auth.Organizer, auth.Admin}

	// Acara dan jenis tiket
	mux.HandleFunc("GET /api/v1/events", a.apiListEvents)
	mux.HandleFunc("GET /api/v1/events/{id}", a.apiGetEvent)
	mux.HandleFunc("PATCH /api/v1/events/{id}",
		a.requireRole(a.apiPatchEvent, staff...))
	mux.HandleFunc("GET /api/v1/events/{id}/ticket-types",
		a.apiTicketTypes)
	mux.HandleFunc("GET /api/v1/events/{id}/ticket-types/stream",
		a.apiTicketTypesStream)

	mux.HandleFunc("GET /api/v1/events/{id}/info", a.apiGetInfo)
	mux.HandleFunc("PUT /api/v1/events/{id}/info",
		a.requireRole(a.apiPutInfo, staff...))

	// Poster acara: unggah oleh penyelenggara pemilik atau admin
	mux.HandleFunc("GET /api/v1/events/{id}/poster", a.apiGetPoster)
	mux.HandleFunc("POST /api/v1/events/{id}/poster-uploads",
		a.requireRole(a.apiPosterUpload, staff...))
	mux.HandleFunc("PUT /api/v1/events/{id}/poster",
		a.requireRole(a.apiSetPoster, staff...))

	// Pintu masuk (Subbab 26.7)
	mux.HandleFunc("GET /api/v1/events/{id}/gate",
		a.requireRole(a.apiGate, staff...))
	mux.HandleFunc("POST /api/v1/events/{id}/check-ins",
		a.requireRole(a.apiCheckIns, staff...))

	// Akun dan sesi
	mux.HandleFunc("POST /api/v1/users", a.perIP(a.apiRegister))
	mux.HandleFunc("GET /api/v1/users/me", a.requireUser(a.apiMe))
	mux.HandleFunc("PATCH /api/v1/users/me", a.requireUser(a.apiRename))
	mux.HandleFunc("GET /api/v1/users/me/consents/newsletter",
		a.requireUser(a.apiGetConsent))
	mux.HandleFunc("PUT /api/v1/users/me/consents/newsletter",
		a.requireUser(a.apiSetConsent))
	mux.HandleFunc("POST /api/v1/users/me/export",
		a.requireUser(a.confirmed(a.apiExport)))
	mux.HandleFunc("POST /api/v1/users/me/erasure",
		a.requireUser(a.confirmed(a.apiErase)))
	mux.HandleFunc("POST /api/v1/sessions", a.apiLogin)
	mux.HandleFunc("DELETE /api/v1/sessions/current",
		a.requireUser(a.apiLogout))

	// Pesanan: hanya untuk pengguna yang masuk
	mux.HandleFunc("GET /api/v1/orders", a.requireUser(a.apiMyOrders))
	mux.HandleFunc("POST /api/v1/orders", a.requireUser(a.apiPlaceOrder))
	mux.HandleFunc("GET /api/v1/orders/{id}", a.requireUser(a.apiGetOrder))
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel",
		a.requireUser(a.apiCancelOrder))

	mux.HandleFunc("POST /api/v1/orders/{id}/payment",
		a.requireUser(a.apiPay))
	mux.HandleFunc("POST /api/v1/orders/{id}/extend",
		a.requireUser(a.apiExtend))
	mux.HandleFunc("GET /api/v1/order-requests/{id}",
		a.requireUser(a.apiOrderRequest))

	// Pengingat acara (Web Push, Subbab 14.6)
	mux.HandleFunc("GET /api/v1/push/key", a.withPush(a.apiPushKey))
	mux.HandleFunc("POST /api/v1/push/subscriptions",
		a.withPush(a.apiPushSubscribe))
	mux.HandleFunc("DELETE /api/v1/push/subscriptions",
		a.withPush(a.apiPushUnsubscribe))

	// Asisten tanya-jawab acara (Subbab 16.10)
	mux.HandleFunc("POST /api/v1/assistant/messages",
		a.withAssistant(a.apiAsk))
	mux.HandleFunc("PUT /api/v1/assistant/messages/{id}/rating",
		a.withAssistant(a.apiRate))
	mux.HandleFunc("DELETE /api/v1/assistant/conversations/{id}",
		a.withAssistant(a.apiForget))

	// Dasbor penyelenggara (GraphQL, Subbab 10.9)
	if a.Dashboard != nil {
		mux.Handle("POST /api/v1/graphql",
			a.requireRole(a.graphql, staff...))
	}

	// Kontrak dan dokumentasi API
	mux.HandleFunc("GET /api/v1/openapi.yaml", serveOpenAPI)
	mux.HandleFunc("GET /docs", serveDocs)

	// Rute API lain dijawab problem+json, bukan halaman 404 teks.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, r, pNotFound, "Endpoint tidak ada")
	})

	// Halaman HTML hasil render server
	mux.HandleFunc("GET /{$}", a.pageListEvents)
	mux.HandleFunc("GET /events/{id}", a.pageShowEvent)
	mux.HandleFunc("GET /privasi", a.pagePrivacy)
	mux.HandleFunc("GET /berhenti/{id}", a.pageUnsubscribe)
	mux.HandleFunc("POST /berhenti/{id}", a.perIP(a.unsubscribe))

	// Aset statis dan pemeriksaan kesehatan
	static, _ := fs.Sub(assets, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/",
		http.FileServerFS(static)))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter,
		r *http.Request) {
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /version", serveVersion)
	mux.HandleFunc("POST /csp-reports", a.perIP(a.cspReport))
	mux.HandleFunc("GET /.well-known/security.txt", a.securityTxt)
	mux.HandleFunc("GET /robots.txt", a.robotsTxt)
	mux.HandleFunc("GET /sitemap.xml", a.sitemap)
	mux.HandleFunc("POST /kunjungan", a.visit)
	if a.WebDir != "" {
		mux.Handle("GET /app/", http.StripPrefix("/app",
			spa(os.DirFS(a.WebDir))))
		mux.HandleFunc("GET /app/event.html", oldEventPage)
	}

	csrf, err := CrossOrigin(a.CORSOrigins, a.crossSite)
	if err != nil {
		panic(err) // origin sudah divalidasi config.Load
	}
	return Chain(mux, a.observed(mux), a.secureHeaders,
		Recover(a.Log), Deadline(patience), CORS(a.CORSOrigins), csrf,
		a.loadUser, a.rateLimit)
}
