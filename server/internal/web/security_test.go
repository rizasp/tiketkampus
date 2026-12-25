package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSecureHeaders(t *testing.T) {
	h := newTestApp(t, func(a *App) {
		a.SecureCookie = true
		a.FilesOrigin = "https://berkas.example"
	})
	for path, code := range map[string]int{"/": 200, "/version": 200,
		"/api/v1/events": 200, "/static/style.css": 200,
		"/api/v1/orders": 401, "/tidak-ada": 404} {
		rec := do(h, "GET", path, "", nil)
		csp := rec.Header().Get("Content-Security-Policy")
		if rec.Code != code || !strings.Contains(csp, "script-src 'self';") ||
			!strings.Contains(csp, "img-src 'self' https://berkas.example;") ||
			!strings.Contains(csp, "frame-ancestors 'none'") {
			t.Errorf("%s: %d, CSP %q", path, rec.Code, csp)
		}
		for name, want := range map[string]string{
			"X-Content-Type-Options":    "nosniff",
			"Strict-Transport-Security": "max-age=31536000",
		} {
			if got := rec.Header().Get(name); got != want {
				t.Errorf("%s: %s = %q", path, name, got)
			}
		}
	}
	// Lewat HTTP di laptop, HSTS tidak dikirim.
	rec := do(newTestApp(t), "GET", "/", "", nil)
	if v := rec.Header().Get("Strict-Transport-Security"); v != "" {
		t.Errorf("HSTS tanpa HTTPS: %q", v)
	}
}

// TestGateHeaders: kelonggaran untuk halaman pintu dan pekerjanya tidak
// bocor ke tempat lain, dan tidak lebih dari yang diperlukan.
func TestGateHeaders(t *testing.T) {
	h := newTestApp(t, func(a *App) {
		a.WebDir = t.TempDir()
		err := os.Mkdir(a.WebDir+"/assets", 0o700)
		for _, name := range []string{"worker-1.js", "gate-1.js"} {
			err = errors.Join(err, os.WriteFile(a.WebDir+"/assets/"+name,
				nil, 0o600))
		}
		if err != nil {
			t.Fatal(err)
		}
	})
	const page, worker = "halaman", "pekerja"
	for path, who := range map[string]string{"/app/gate/1": page,
		"/app/assets/worker-1.js": worker, "/app/assets/gate-1.js": "",
		"/app/": "", "/app/events/1": "", "/app/gate/": "",
		"/api/v1/events/1/gate": ""} {
		header := do(h, "GET", path, "", nil).Header()
		csp := header.Get("Content-Security-Policy")
		camera := header.Get("Permissions-Policy")
		if strings.Contains(csp, "'wasm-unsafe-eval'") != (who == worker) ||
			strings.Contains(csp, "trusted-types sw gate;") != (who == page) ||
			strings.Contains(camera, "camera=(self)") != (who == page) ||
			strings.Contains(csp, "'unsafe-") {
			t.Errorf("%s: %s, %s", path, csp, camera)
		}
	}
}

// TestInlineScripts menjaga janji CSP: halaman kita sendiri tidak
// memuat skrip atau gaya inline yang akan diblokir browser.
func TestInlineScripts(t *testing.T) {
	h := newTestApp(t)
	for _, path := range []string{"/", "/events/1", "/docs"} {
		page := do(h, "GET", path, "", nil).Body.String()
		for _, bad := range []string{"<script>", " style=", " onclick=",
			"javascript:"} {
			if strings.Contains(page, bad) {
				t.Errorf("%s memuat %s", path, bad)
			}
		}
	}
}

func TestSecurityLog(t *testing.T) {
	var out bytes.Buffer
	h := newTestApp(t, func(a *App) {
		a.Log = slog.New(slog.NewJSONHandler(&out, nil))
		a.Guests = &RateLimiter{Rate: 0.01, Burst: 3}
	})
	const secret = "tebakan-rahasia"
	guess := `{"email":"Rina@mhs.example","password":"` + secret + `"}`
	for range 6 {
		do(h, "POST", "/api/v1/sessions", guess, nil)
	}
	ukm := login(t, h, "ukm@musik.example")
	login(t, h, "admin@tk.example")
	do(h, "PATCH", "/api/v1/events/1", `{"title":"x"}`, ukm,
		"Content-Type: application/merge-patch+json", `If-Match: "v1"`)
	do(h, "POST", "/api/v1/sessions", guess, nil,
		"Sec-Fetch-Site: cross-site", "Origin: https://jahat.example")
	report := `{"csp-report":{"effective-directive":"script-src-elem",
		"blocked-uri":"inline","document-uri":"https://a/x?email=rina"}}`
	for range 4 {
		do(h, "POST", "/csp-reports", report, nil)
	}

	count := map[string]int{}
	accounts := map[string]bool{}
	for line := range strings.Lines(out.String()) {
		var e struct{ Msg, Event, Account string }
		if json.Unmarshal([]byte(line), &e) != nil || e.Msg != "keamanan" {
			continue
		}
		count[e.Event]++
		if e.Account != "" {
			accounts[e.Account] = true
		}
	}
	for name, want := range map[string]int{"authn_login_fail": 5,
		"authn_login_lock": 1, "authn_login_success": 2, "authz_fail": 1,
		"malicious_csrf": 1, "malicious_csp_violation": 3,
		"excess_rate_limit_exceeded": 1} {
		if count[name] != want {
			t.Errorf("%s: %d, seharusnya %d", name, count[name], want)
		}
	}
	if len(accounts) != 1 {
		t.Errorf("akun yang sama tercatat sebagai %v", accounts)
	}
	for _, bad := range []string{secret, "mhs.example", "email=rina"} {
		if strings.Contains(strings.ToLower(out.String()), bad) {
			t.Errorf("log memuat %q", bad)
		}
	}
}

func TestDeviceCookie(t *testing.T) {
	h := newTestApp(t)
	good := `{"email":"rina@mhs.example","password":"` + pw + `"}`
	bad := `{"email":"rina@mhs.example","password":"tebakan"}`
	rec := do(h, "POST", "/api/v1/sessions", good, nil)
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 || cookies[1].Name != "perangkat" ||
		!cookies[1].HttpOnly {
		t.Fatalf("cookie = %v", cookies)
	}
	for range 6 {
		do(h, "POST", "/api/v1/sessions", bad, nil)
	}
	if rec = do(h, "POST", "/api/v1/sessions", good, nil); rec.Code != 429 {
		t.Errorf("browser asing: %d", rec.Code)
	}
	rec = do(h, "POST", "/api/v1/sessions", good, cookies[1])
	if rec.Code != 201 {
		t.Errorf("browser Rina: %d", rec.Code)
	}
}

func TestSecurityTxt(t *testing.T) {
	const path = "/.well-known/security.txt"
	if rec := do(newTestApp(t), "GET", path, "", nil); rec.Code != 404 {
		t.Errorf("tanpa kontak: %d", rec.Code)
	}
	h := newTestApp(t, func(a *App) {
		a.SecurityContact = "mailto:keamanan@kampus.example"
	})
	rec := do(h, "GET", path, "", nil)
	field := func(name string) string {
		_, rest, _ := strings.Cut(rec.Body.String(), name+": ")
		value, _, _ := strings.Cut(rest, "\n")
		return value
	}
	until, err := time.Parse(time.RFC3339, field("Expires"))
	if err != nil || time.Until(until) < 30*24*time.Hour ||
		field("Contact") != "mailto:keamanan@kampus.example" {
		t.Errorf("security.txt = %s, %v", rec.Body, err)
	}
}

// TestSpoofedAddress: tanpa proxy, X-Forwarded-For karangan diabaikan.
func TestSpoofedAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	if ip := (&App{}).clientIP(r); ip != "192.0.2.1" {
		t.Errorf("clientIP = %s", ip)
	}
}
