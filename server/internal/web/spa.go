package web

import (
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// spaRoutes adalah alamat yang dikenal router di web-react/src/routes.tsx.
// {x} mewakili satu bagian path; benar tidaknya ID diperiksa API.
var spaRoutes = []string{"/{$}", "/events/{id}", "/cart", "/checkout",
	"/login", "/tickets", "/assistant", "/account",
	"/erased"}

// shellCache: browser selalu menanyakan index.html lagi, CDN boleh
// menjawabnya selama sepuluh detik. Sesudah deploy, halaman lama masih
// menunjuk berkas assets/ lama yang juga masih ada di CDN.
const shellCache = "public, max-age=0, s-maxage=10"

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
		if strings.HasPrefix(name, "assets/worker-") {
			gateWorker(w.Header())
		}
		serveCompressed(w, r, dist, name)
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

	shell := func(name string, status int) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			page, err := fs.ReadFile(dist, name)
			if err != nil {
				http.Error(w, "Jalankan npm run build di web-react",
					http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", shellCache)
			w.WriteHeader(status)
			w.Write(page)
		}
	}
	mux.HandleFunc("GET /gate/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		gatePage(w.Header())
		shell("gate.html", http.StatusOK)(w, r)
	})
	for _, route := range spaRoutes {
		mux.HandleFunc("GET "+route, shell("index.html", http.StatusOK))
	}
	mux.HandleFunc("GET /", shell("index.html", http.StatusNotFound))
	return mux
}

// serveCompressed memilih bentuk terkompresi yang dibuat saat build
// (precompress di vite.config.ts) bila browser menerimanya.
func serveCompressed(w http.ResponseWriter, r *http.Request, dist fs.FS,
	name string) {
	h := w.Header()
	h.Add("Vary", "Accept-Encoding")
	for _, e := range []struct{ encoding, ext string }{
		{"br", ".br"}, {"gzip", ".gz"},
	} {
		if !accepts(r, e.encoding) {
			continue
		}
		if _, err := fs.Stat(dist, name+e.ext); err != nil {
			continue
		}
		h.Set("Content-Encoding", e.encoding)
		h.Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		name += e.ext
		break
	}
	http.ServeFileFS(w, r, dist, name)
}

// accepts membaca Accept-Encoding: "gzip, br;q=0" berarti br ditolak.
func accepts(r *http.Request, encoding string) bool {
	for _, v := range r.Header.Values("Accept-Encoding") {
		for part := range strings.SplitSeq(v, ",") {
			name, q, _ := strings.Cut(part, ";")
			if strings.TrimSpace(name) != encoding {
				continue
			}
			q = strings.TrimPrefix(strings.TrimSpace(q), "q=")
			weight, err := strconv.ParseFloat(q, 64)
			return err != nil || weight > 0
		}
	}
	return false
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
