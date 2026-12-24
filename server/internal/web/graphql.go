package web

import (
	"mime"
	"net/http"

	"tiketkampus/internal/auth"
)

// graphql meneruskan request ke handler GraphQL (paket graph) dengan
// pengguna yang sudah lolos requireRole di context-nya. Resolver
// membaca pengguna itu untuk memilih acara yang boleh dilihat.
func (a *App) graphql(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != "application/json" {
		writeProblem(w, r, pMediaType, "Gunakan application/json.")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	a.Dashboard.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), u)))
}
