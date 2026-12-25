package web

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"

	"tiketkampus/internal/event"
)

// searchable: alamat yang boleh muncul di hasil pencarian. Selebihnya
// (akun, keranjang, API, staging) mendapat X-Robots-Tag: noindex.
func searchable(r *http.Request) bool {
	p := r.URL.Path
	switch {
	case p == "/":
		return !r.URL.Query().Has("q")
	case strings.HasPrefix(p, "/events/"), strings.HasPrefix(p, "/static/"):
		return true
	case strings.HasPrefix(p, "/api/v1/events/"): // gambar di JSON-LD
		return strings.HasSuffix(p, "/poster")
	}
	return p == "/privasi" || p == "/robots.txt" || p == "/sitemap.xml"
}

// robotsTxt tidak menutup apa pun selain API. Perayap yang dilarang
// masuk tidak pernah membaca noindex, dan alamatnya tetap dapat muncul.
func (a *App) robotsTxt(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	text := "User-agent: *\nDisallow: /api/\n" +
		"Allow: /api/v1/events/*/poster\n"
	if a.Index {
		text += "\nSitemap: " + a.BaseURL + "/sitemap.xml\n"
	}
	_, _ = io.WriteString(w, text)
}

type sitemapURL struct {
	Loc string `xml:"loc"`
}

// sitemap memuat halaman acara yang belum lewat. Tanpa <lastmod>: kita
// tidak mencatat kapan sebuah acara diubah, dan tanggal karangan lebih
// buruk daripada tidak ada tanggal.
func (a *App) sitemap(w http.ResponseWriter, r *http.Request) {
	urls := []sitemapURL{{a.BaseURL + "/"}, {a.BaseURL + "/privasi"}}
	for after := (*event.Position)(nil); len(urls) < 50_000; {
		events, next, err := a.Events.List(r.Context(), "", after,
			event.MaxLimit)
		if err != nil {
			a.serverError(w, r, err)
			return
		}
		for _, e := range events {
			urls = append(urls, sitemapURL{
				fmt.Sprintf("%s/events/%d", a.BaseURL, e.ID)})
		}
		if after = next; next == nil {
			break
		}
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	cachePublic(w)
	_, _ = io.WriteString(w, xml.Header)
	_ = xml.NewEncoder(w).Encode(struct {
		XMLName xml.Name     `xml:"urlset"`
		NS      string       `xml:"xmlns,attr"`
		URLs    []sitemapURL `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: urls})
}
