package web

import (
	"net/http"
)

// serveOpenAPI menyajikan kontrak API. Berkas yang sama dipakai test
// kontrak (contract_test.go) dan diperiksa Spectral di CI, sehingga
// dokumen, test, dan server tidak dapat diam-diam berbeda.
func serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	b, _ := assets.ReadFile("openapi.yaml")
	w.Header().Set("Content-Type", "application/yaml") // RFC 9512
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

// serveDocs menyajikan dokumentasi interaktif (Swagger UI) yang
// membaca /api/v1/openapi.yaml.
func serveDocs(w http.ResponseWriter, r *http.Request) {
	b, _ := assets.ReadFile("docs.html")
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", docsPolicy)
	w.Write(b)
}
