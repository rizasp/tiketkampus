package web

import (
	"encoding/xml"
	"strings"
	"testing"
)

func TestSearchable(t *testing.T) {
	open := newTestApp(t, func(a *App) { a.Index = true })
	for path, want := range map[string]string{
		"/": "", "/events/1": "", "/privasi": "", "/robots.txt": "",
		"/?q=konser": "noindex", "/app/events/1": "noindex",
		"/api/v1/events": "noindex", "/healthz": "noindex",
		"/api/v1/events/1/poster": "",
	} {
		got := do(open, "GET", path, "", nil).Header().Get("X-Robots-Tag")
		if got != want {
			t.Errorf("%s: X-Robots-Tag = %q, seharusnya %q", path, got,
				want)
		}
	}
	// Staging dan komputer sendiri: tidak ada yang boleh muncul.
	closed := newTestApp(t)
	for _, path := range []string{"/", "/events/1", "/sitemap.xml"} {
		if do(closed, "GET", path, "", nil).Header().
			Get("X-Robots-Tag") != "noindex" {
			t.Errorf("%s dapat muncul di pencarian", path)
		}
	}
}

func TestRobots(t *testing.T) {
	open := newTestApp(t, func(a *App) { a.Index = true })
	contains(t, "robots.txt", do(open, "GET", "/robots.txt", "", nil).
		Body.String(), "Disallow: /api/\n",
		"Sitemap: https://tiket.kampus.example/sitemap.xml")
	closed := do(newTestApp(t), "GET", "/robots.txt", "", nil).Body.String()
	if strings.Contains(closed, "Sitemap") ||
		strings.Contains(closed, "Disallow: /\n") {
		t.Errorf("staging harus boleh dibaca supaya noindex terlihat:\n%s",
			closed)
	}
}

func TestSitemap(t *testing.T) {
	h := newTestApp(t, func(a *App) { a.Index = true })
	rec := do(h, "GET", "/sitemap.xml", "", nil)
	var doc struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	// Beranda, privasi, dan tiga acara. Acara 4 sudah lewat.
	if len(doc.URLs) != 5 ||
		doc.URLs[2].Loc != "https://tiket.kampus.example/events/1" {
		t.Errorf("sitemap = %+v", doc.URLs)
	}
}
