package web

import (
	"io/fs"
	"net/http"
	"strings"
)

// spaRoutes adalah alamat yang dikenal router di web-react/src/routes.tsx.
// {x} mewakili satu bagian path; benar tidaknya ID diperiksa API.
var spaRoutes = []string{"/{$}", "/events/{id}", "/cart", "/checkout",
	"/login", "/tickets", "/assistant", "/account",
	"/erased"}

// spa menyajikan hasil build web-react. Berkas dikirim apa adanya; rute
// yang dikenal router mendapat index.html; sisanya index.html juga,
// tetapi dengan kode 404.
func spa(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	mux := http.NewServeMux()

	// Nama berkas di assets/ memuat hash isinya: isi baru berarti nama
	// baru, jadi yang lama boleh disimpan selamanya.
	mux.HandleFunc("GET /assets/", func(w http.ResponseWriter,
		r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if info, err := fs.Stat(dist, name); err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control",
			"public, max-age=31536000, immutable")
		files.ServeHTTP(w, r)
	})
	mux.Handle("GET /posters/", files)

	// Alamat berkas PWA tetap dari versi ke versi, jadi harus selalu
	// ditanyakan ulang: tanpa itu versi baru terlambat diketahui.
	pwa := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		if strings.HasSuffix(r.URL.Path, ".webmanifest") {
			w.Header().Set("Content-Type", "application/manifest+json")
		}
		files.ServeHTTP(w, r)
	}
	mux.HandleFunc("GET /sw.js", pwa)
	mux.HandleFunc("GET /manifest.webmanifest", pwa)
	mux.HandleFunc("GET /icons/", pwa)

	shell := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			page, err := fs.ReadFile(dist, "index.html")
			if err != nil {
				http.Error(w, "Jalankan npm run build di web-react",
					http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(status)
			w.Write(page)
		}
	}
	for _, route := range spaRoutes {
		mux.HandleFunc("GET "+route, shell(http.StatusOK))
	}
	mux.HandleFunc("GET /", shell(http.StatusNotFound))
	return mux
}

// oldEventPage meneruskan alamat Bab 5 sampai 11, yang mungkin sudah
// tersimpan di bookmark atau di grup obrolan.
func oldEventPage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" || strings.Trim(id, "0123456789") != "" {
		http.Redirect(w, r, "/app/", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/app/events/"+id, http.StatusMovedPermanently)
}
