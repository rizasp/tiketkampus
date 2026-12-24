package web

import (
	"net/http"
)

// Commit adalah asal kode program ini. Diisi saat image dibangun:
// go build -ldflags "-X tiketkampus/internal/web.Commit=..."
var Commit = "dev"

// serveVersion menjawab "versi mana yang sedang berjalan?". Pipeline
// memakainya untuk memastikan yang terpasang memang yang dikirim.
func serveVersion(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"commit": Commit})
}
