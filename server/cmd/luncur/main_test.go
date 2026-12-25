package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const good = `<title>Konser</title>
<link rel="canonical" href="%[1]s"><meta name="description" content="Aula">
<script type="application/ld+json">{"name":"Konser",
"startDate":"2027-01-15T09:00:00+07:00",
"location":{"name":"Aula","address":"Aula"}}</script>`

func TestPage(t *testing.T) {
	const u = "https://x.example/events/1"
	body := fmt.Sprintf(good, u)
	for name, c := range map[string]struct {
		old, new string
		ok       bool
	}{
		"utuh":             {"", "", true},
		"canonical salah":  {`href="https://x`, `href="http://localhost`, false},
		"tanpa deskripsi":  {`content="Aula"`, `content=""`, false},
		"JSON rusak":       {`"name":"Konser",`, `"name":"Konser"`, false},
		"tanpa tempat":     {`"name":"Aula"`, `"name":""`, false},
		"waktu tanpa zona": {"+07:00", "", false},
	} {
		p := Page{Status: 200, Body: strings.Replace(body, c.old, c.new, 1)}
		if err := page(p, u); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestRun: situs yang menjawab 200 untuk segalanya, tanpa header apa pun,
// harus gagal di hampir semua pemeriksaan.
func TestRun(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,
		_ *http.Request) {
		fmt.Fprint(w, "<p>Situs sedang disiapkan</p>")
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	var out strings.Builder
	Run(&Site{Base: u, Client: srv.Client()}, &out)
	for _, want := range []string{"GAGAL HTTP dialihkan",
		"ok    sertifikat", "GAGAL header keamanan", "GAGAL versi",
		"/metrics menjawab 200", "GAGAL sitemap"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("tidak ada %q di:\n%s", want, &out)
		}
	}
}
