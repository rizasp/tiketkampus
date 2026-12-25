package web

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"tiketkampus/internal/assistant"
)

// promise adalah satu janji kontrak: operasi ini dapat menjawab
// dengan kode status ini.
type promise struct {
	method, path string
	status       int
}

func (p promise) String() string {
	return fmt.Sprintf("%s %s %d", p.method, p.path, p.status)
}

// kept mencatat janji yang pernah terlihat ditepati di dalam test.
var kept sync.Map

func record(r *http.Request, status int) {
	got := strings.Split(r.URL.Path, "/")
	for _, p := range promises {
		want := strings.Split(p.path, "/")
		if p.method != r.Method || p.status != status ||
			len(want) != len(got) {
			continue
		}
		same := func(a, b string) bool {
			return a == b || strings.HasPrefix(a, "{")
		}
		if slices.EqualFunc(want, got, same) {
			kept.Store(p, true)
		}
	}
}

// elsewhere: janji yang ditepati oleh test di luar checkContract.
var elsewhere = []string{
	"GET /api/v1/events/{id}/ticket-types/stream 200", // TestStream
	"POST /api/v1/graphql 200",                        // paket graph
	"POST /api/v1/graphql 400", "POST /api/v1/graphql 422",
}

// webhook dilayani cmd/pembayaran, dan janjinya diuji di sana.
const webhook = "/api/v1/payments/webhook"

// TestMain menolak kontrak yang menjanjikan sesuatu yang tidak pernah
// diuji. Hanya berlaku bila seluruh test paket ini dijalankan.
func TestMain(m *testing.M) {
	code := m.Run()
	partial := testing.Short()
	for _, name := range []string{"test.run", "test.skip", "test.list"} {
		partial = partial || flag.Lookup(name).Value.String() != ""
	}
	for _, p := range promises {
		_, ok := kept.Load(p)
		if !ok && !partial && p.path != webhook &&
			!slices.Contains(elsewhere, p.String()) {
			fmt.Println("dijanjikan, tidak pernah diuji:", p)
			code = 1
		}
	}
	os.Exit(code)
}

// TestPromises mengambil soalnya dari kontrak. Untuk setiap janji 400,
// 401, 403, 413, 415, 429, dan 503 ada satu cara umum memicunya, jadi
// endpoint baru ikut diuji begitu tertulis di openapi.yaml.
func TestPromises(t *testing.T) {
	type target struct {
		http.Handler
		admin *http.Cookie
	}
	start := func(change func(*App)) target {
		h := newTestApp(t, change)
		return target{h, login(t, h, "admin@tk.example")}
	}
	ready := start(func(a *App) {
		a.Limiter, a.Assistant = nil, assistant.New(assistant.Service{})
		a.Dashboard = http.NotFoundHandler()
	})
	busy := start(func(a *App) {
		a.Limiter, a.Assistant = &RateLimiter{}, &assistant.Service{}
		a.Guests = &RateLimiter{}
	})
	off := start(func(a *App) {
		a.Posters, a.Push, a.Payment, a.Gate = nil, nil, nil, nil
	})
	for _, p := range promises {
		if slices.Contains(special, p.String()) || p.path == webhook {
			continue
		}
		on, cookie := ready, ready.admin
		body := "{" // JSON yang terputus
		kind, site := "application/json", "same-origin"
		if p.method == "PATCH" {
			kind = "application/merge-patch+json"
		}
		switch p.status {
		case 400:
		case 401:
			cookie = nil
		case 403:
			site = "cross-site"
		case 413:
			body = `{"a":"` + strings.Repeat("a", 1<<16) + `"}`
		case 415:
			kind = "text/plain"
		case 429:
			on, cookie = busy, busy.admin
		case 503:
			on, cookie = off, off.admin
		default:
			continue
		}
		t.Run(p.String(), func(t *testing.T) {
			path := strings.Replace(p.path, "{id}", "1", 1)
			rec := do(on, p.method, path, body, cookie,
				"Content-Type: "+kind, `If-Match: "v1"`,
				"Sec-Fetch-Site: "+site)
			if rec.Code != p.status {
				t.Errorf("dijawab %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// special: syaratnya khusus, jadi diuji di test-nya sendiri.
var special = []string{
	"GET /api/v1/events 400",
	"GET /api/v1/orders 400",
	"GET /api/v1/events/{id}/gate 403", // menurut peran: TestAccess
	"POST /api/v1/sessions 401",
	"POST /api/v1/sessions 429",
	"POST /api/v1/graphql 400",
	"POST /api/v1/users 503", // TestBusy
	"POST /api/v1/users/me/export 503",
	"POST /api/v1/users/me/erasure 503",
	"POST /api/v1/sessions 503",
}

// TestRemainingPromises memuat janji yang ditemukan TestMain belum
// pernah diuji, dan yang syaratnya tidak dapat dibuat umum.
func TestRemainingPromises(t *testing.T) {
	h := newTestApp(t)
	admin := login(t, h, "admin@tk.example")
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/events/1/ticket-types", "", 200},
		{"GET", "/events/999/ticket-types", "", 404},
		{"GET", "/events/999/info", "", 404},
		{"GET", "/events/1/poster", "", 404}, // belum punya poster
		{"PUT", "/events/999/poster", `{"key":"events/999/a.png"}`, 404},
		{"POST", "/events/1/poster-uploads",
			`{"content_type":"text/html","size":1000}`, 422},
		{"GET", "/orders?cursor=!", "", 400},
		{"POST", "/orders/7/cancel", "", 409}, // sudah dibayar
		{"POST", "/orders/7/payment", "", 409},
	} {
		rec := do(h, tc.method, "/api/v1"+tc.path, tc.body, admin)
		if rec.Code != tc.want {
			t.Errorf("%s %s: %d, seharusnya %d %s", tc.method, tc.path,
				rec.Code, tc.want, rec.Body)
		}
	}
	guess := `{"email":"rina@mhs.example","password":"tebakan"}`
	for i := range 6 {
		want := 401
		if i == 5 {
			want = 429 // akun ini dikunci sementara
		}
		rec := do(h, "POST", "/api/v1/sessions", guess, nil)
		if rec.Code != want {
			t.Errorf("tebakan ke-%d: %d", i+1, rec.Code)
		}
	}
}
