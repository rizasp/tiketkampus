package web

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/order"
)

// access adalah matriks akses TiketKampus. Kolomnya: tamu, Rina (peserta
// dan pemilik pesanan 7), UKM (panitia lain), HMIF (panitia pemilik
// acara 1), dan admin. 1 = 401, 3 = 403, 4 = 404, y = boleh.
var access = map[string]string{
	"GET /api/v1/events":                          "yyyyy",
	"GET /api/v1/events/{id}":                     "yyyyy",
	"PATCH /api/v1/events/{id}":                   "134yy",
	"GET /api/v1/events/{id}/ticket-types":        "yyyyy",
	"GET /api/v1/events/{id}/ticket-types/stream": "yyyyy",
	"GET /api/v1/events/{id}/info":                "yyyyy",
	"PUT /api/v1/events/{id}/info":                "134yy",
	"PUT /api/v1/events/{id}/poster":              "134yy",
	"POST /api/v1/events/{id}/poster-uploads":     "134yy",
	"GET /api/v1/events/{id}/gate":                "134yy",
	"POST /api/v1/events/{id}/check-ins":          "134yy",
	"POST /api/v1/users":                          "yyyyy",
	"GET /api/v1/users/me":                        "1yyyy",
	"PATCH /api/v1/users/me":                      "1yyyy",
	"GET /api/v1/users/me/consents/newsletter":    "1yyyy",
	"PUT /api/v1/users/me/consents/newsletter":    "1yyyy",
	"POST /api/v1/users/me/export":                "1yyyy",
	"POST /api/v1/users/me/erasure":               "1yyyy",
	"POST /api/v1/sessions":                       "yyyyy",
	"DELETE /api/v1/sessions/current":             "1yyyy",
	"GET /api/v1/orders":                          "1yyyy",
	"POST /api/v1/orders":                         "1yyyy",
	"GET /api/v1/orders/{id}":                     "1y444", // admin pun
	"POST /api/v1/orders/{id}/cancel":             "1y444",
	"POST /api/v1/orders/{id}/payment":            "1y444",
	"POST /api/v1/orders/{id}/extend":             "1y444",
	"GET /api/v1/order-requests/{id}":             "1y444",
	"GET /api/v1/push/key":                        "1yyyy",
	"POST /api/v1/push/subscriptions":             "1yyyy",
	"DELETE /api/v1/push/subscriptions":           "1yyyy",
	"POST /api/v1/assistant/messages":             "1yyyy",
	"PUT /api/v1/assistant/messages/{id}/rating":  "1yyyy",
	"POST /api/v1/graphql":                        "13yyy",

	// Diuji di tempat lain: poster (TestPosterAccess) dan percakapan
	// asisten (paket assistant, langsung di basis data).
	"GET /api/v1/events/{id}/poster":              "",
	"DELETE /api/v1/assistant/conversations/{id}": "",
}

// rinaOrders: pesanan 7 hanya milik Rina, seperti di basis data.
type rinaOrders struct{ stubOrders }

func (rinaOrders) Get(ctx context.Context, id, userID int) (order.Order,
	error) {
	if userID != 4 {
		return order.Order{}, order.ErrOrderNotFound
	}
	return stubOrders{}.Get(ctx, id, userID)
}

func (o rinaOrders) Extend(ctx context.Context, id, userID int) (order.Order,
	error) {
	return o.Get(ctx, id, userID)
}

func (o rinaOrders) Cancel(ctx context.Context, id, userID int) error {
	_, err := o.Get(ctx, id, userID)
	return err
}

// dashboardStub menggantikan dasbor GraphQL: request yang sampai ke sini sudah
// melewati pemeriksaan peran.
func dashboardStub(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"data": nil})
}

// TestAccess memeriksa setiap operasi di kontrak dengan lima peran.
// Operasi baru yang belum ditulis di matriks membuat test ini gagal.
func TestAccess(t *testing.T) {
	who := []string{"", "rina@mhs.example", "ukm@musik.example",
		"panitia@hmif.example", "admin@tk.example"}
	seen := map[string]bool{}
	for _, p := range promises {
		if p.path == webhook { // dilayani cmd/pembayaran
			continue
		}
		op := p.method + " " + p.path
		want, ok := access[op]
		if !ok {
			t.Errorf("%s belum ada di matriks akses", op)
		}
		if seen[op] || want == "" {
			continue
		}
		seen[op] = true
		h := newTestApp(t, func(a *App) { // acara kembali ke versi 1
			a.Limiter, a.Assistant = nil, assistant.New(assistant.Service{})
			a.Dashboard = http.HandlerFunc(dashboardStub)
			a.Orders = order.NewService(rinaOrders{}, nil)
		})
		for i, email := range who {
			var c *http.Cookie
			if email != "" {
				c = login(t, h, email)
			}
			body, kind := `{}`, "application/json"
			if strings.HasSuffix(p.path, "/graphql") {
				body = `{"query":"{ me }"}`
			}
			if p.path == "/api/v1/sessions" { // 401 di sini: salah sandi
				body = `{"email":"rina@mhs.example","password":"` + pw + `"}`
			}
			if p.method == "PATCH" {
				kind = "application/merge-patch+json"
			}
			id := map[bool]string{true: "7", false: "1"}[strings.
				Contains(p.path, "orders/")]
			rec := do(h, p.method, strings.Replace(p.path, "{id}", id, 1),
				body, c, "Content-Type: "+kind, `If-Match: "v1"`)
			got := map[int]string{401: "1", 403: "3", 404: "4"}[rec.Code]
			if got == "" {
				got = "y"
			}
			if got != want[i:i+1] {
				t.Errorf("%s sebagai %q: %d %s, seharusnya %c", op, email,
					rec.Code, rec.Body, want[i])
			}
		}
	}
}
