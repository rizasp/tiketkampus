package web

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// policy menyusun Content-Security-Policy. default-src 'none' menutup
// semuanya; setelah itu hanya yang memang dipakai yang dibuka. files
// adalah origin penyimpanan poster, atau "".
func policy(files string) string {
	return strings.Join([]string{
		"default-src 'none'",
		"script-src 'self'", // tanpa skrip inline, tanpa CDN
		"style-src 'self'",
		strings.TrimSpace("img-src 'self' " + files),
		"connect-src 'self'",
		"manifest-src 'self'",
		"worker-src 'self'",
		"base-uri 'none'",        // tidak ikut default-src
		"form-action 'self'",     // tidak ikut default-src
		"frame-ancestors 'none'", // tidak ikut default-src
		"require-trusted-types-for 'script'",
		"trusted-types sw", // satu-satunya kebijakan, lihat pwa.ts
		"report-uri /csp-reports",
	}, "; ")
}

// gatePage melonggarkan dua hal untuk halaman petugas pintu: kamera, dan
// satu kebijakan Trusted Types untuk menyalakan pekerjanya.
func gatePage(h http.Header) {
	loosen(h, "trusted-types sw", "trusted-types sw gate")
	h.Set("Permissions-Policy",
		"camera=(self), geolocation=(), microphone=()")
}

// gateWorker mengizinkan WebAssembly. Worker memakai CSP dari berkasnya
// sendiri, bukan dari halaman yang menyalakannya, jadi izin ini tidak
// berlaku di halaman mana pun. eval() tetap ditolak.
func gateWorker(h http.Header) {
	loosen(h, "script-src 'self'", "script-src 'self' 'wasm-unsafe-eval'")
}

func loosen(h http.Header, from, to string) {
	const name = "Content-Security-Policy"
	h.Set(name, strings.Replace(h.Get(name), from, to, 1))
}

// docsPolicy hanya untuk /docs. Swagger UI datang dari CDN: yang
// diizinkan adalah satu versi satu paket, bukan seluruh jsDelivr, yang
// menyajikan paket npm milik siapa saja.
const docsPolicy = "default-src 'none'; " +
	"script-src 'self' " + swagger + "; " +
	"style-src " + swagger + "; " +
	"img-src 'self' data:; connect-src 'self'; base-uri 'none'; " +
	"form-action 'none'; frame-ancestors 'none'; " +
	"report-uri /csp-reports"

const swagger = "https://cdn.jsdelivr.net/npm/swagger-ui-dist@5.36.0/"

// secureHeaders memasang header keamanan di setiap respons, juga di
// respons kesalahan. Handler boleh menggantinya, seperti serveDocs.
func (a *App) secureHeaders(next http.Handler) http.Handler {
	csp := policy(a.FilesOrigin)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		h.Set("Permissions-Policy",
			"camera=(), geolocation=(), microphone=()")
		if !a.Index || !searchable(r) {
			h.Set("X-Robots-Tag", "noindex")
		}
		if a.SecureCookie { // hanya bermakna lewat HTTPS
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// cspReport menerima laporan pelanggaran CSP dari browser. Isinya
// dikirim siapa saja, jadi hanya potongan pendek yang dicatat, dan
// query string dibuang karena dapat memuat data pribadi.
func (a *App) cspReport(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<14))
	var in struct {
		Report struct {
			Directive string `json:"effective-directive"`
			Blocked   string `json:"blocked-uri"`
			Page      string `json:"document-uri"`
		} `json:"csp-report"`
	}
	if err != nil || json.Unmarshal(body, &in) != nil {
		writeProblem(w, r, pBadRequest, "Bukan laporan CSP.")
		return
	}
	a.security(r, "malicious_csp_violation",
		"directive", clip(in.Report.Directive),
		"blocked", clip(in.Report.Blocked), "page", clip(in.Report.Page))
	w.WriteHeader(http.StatusNoContent)
}

func clip(s string) string {
	s, _, _ = strings.Cut(s, "?")
	return s[:min(len(s), 200)]
}

// securityTxt (RFC 9116) memberi tahu penemu celah ke mana melapor.
// Expires sengaja dekat: berkas yang masih disajikan berarti aplikasi
// ini masih dirawat.
func (a *App) securityTxt(w http.ResponseWriter, r *http.Request) {
	if a.SecurityContact == "" {
		http.NotFound(w, r)
		return
	}
	expires := time.Now().AddDate(0, 3, 0).UTC().Truncate(24 * time.Hour)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "Contact: "+a.SecurityContact+
		"\nExpires: "+expires.Format(time.RFC3339)+
		"\nPreferred-Languages: id, en"+
		"\nCanonical: "+a.BaseURL+"/.well-known/security.txt\n")
}
