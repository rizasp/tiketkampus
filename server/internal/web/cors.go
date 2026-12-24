package web

import (
	"net/http"
	"slices"
	"strings"
)

// Header yang boleh dikirim dan dibaca JavaScript dari origin lain.
const (
	corsAllowHeaders = "Content-Type, If-Match, If-None-Match, " +
		"Idempotency-Key"
	corsExposeHeaders = "ETag, Location, Retry-After, " +
		"Idempotent-Replayed, X-Request-Id"
)

// CORS mengizinkan halaman dari origins memanggil API dengan cookie
// (credentials). Origin di luar daftar tidak mendapat header apa pun,
// sehingga browser memblokir JavaScript-nya membaca respons.
func CORS(origins []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter,
			r *http.Request) {
			origin := r.Header.Get("Origin")
			h := w.Header()
			h.Add("Vary", "Origin") // respons berbeda per origin
			if origin == "" || !slices.Contains(origins, origin) {
				next.ServeHTTP(w, r)
				return
			}
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions &&
				r.Header.Get("Access-Control-Request-Method") != "" {
				// Preflight: browser bertanya dulu sebelum request
				// yang "tidak sederhana" (PATCH, JSON, header khusus).
				h.Add("Vary", "Access-Control-Request-Method, "+
					"Access-Control-Request-Headers")
				h.Set("Access-Control-Allow-Methods",
					"GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			h.Set("Access-Control-Expose-Headers", corsExposeHeaders)
			next.ServeHTTP(w, r)
		})
	}
}

// CrossOrigin menolak request yang mengubah data (POST, PUT, DELETE,
// ...) bila datang dari situs lain, berdasarkan header Sec-Fetch-Site
// atau Origin dari browser (Subbab 9.3). Origin yang diizinkan CORS
// juga harus dipercaya di sini; kalau tidak, CORS mengizinkan tetapi
// perlindungan CSRF menolak.
func CrossOrigin(trusted []string, deny http.HandlerFunc) (Middleware,
	error) {
	p := http.NewCrossOriginProtection()
	for _, o := range trusted {
		if err := p.AddTrustedOrigin(strings.TrimSpace(o)); err != nil {
			return nil, err
		}
	}
	p.SetDenyHandler(deny)
	return p.Handler, nil
}

// crossSite menjawab request lintas situs yang ditolak CrossOrigin.
func (a *App) crossSite(w http.ResponseWriter, r *http.Request) {
	a.security(r, "malicious_csrf", "from",
		clip(r.Header.Get("Origin")))
	writeProblem(w, r, pForbidden, "Request lintas situs ditolak.")
}
