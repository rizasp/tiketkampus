package web

import (
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPA(t *testing.T) {
	h := spa(fstest.MapFS{
		"index.html":         {Data: []byte("kerangka")},
		"assets/main-ab1.js": {Data: []byte("kode")},
		"sw.js":              {Data: []byte("pekerja")},
	})
	for _, tc := range []struct {
		path   string
		status int
		body   string
		cache  string
	}{
		{"/", 200, "kerangka", "no-cache"},
		{"/events/7", 200, "kerangka", "no-cache"},
		{"/tickets", 200, "kerangka", "no-cache"},
		{"/tidak-ada", 404, "kerangka", "no-cache"},
		{"/sw.js", 200, "pekerja", "no-cache"},
		{"/assets/main-ab1.js", 200, "kode", "immutable"},
		// Berkas lama setelah deploy baru: jangan dijawab HTML.
		{"/assets/main-lama.js", 404, "404 page not found", ""},
		{"/assets/", 404, "404 page not found", ""},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", tc.path, nil))
		cache := rec.Header().Get("Cache-Control")
		if rec.Code != tc.status || !strings.Contains(cache, tc.cache) ||
			strings.TrimSpace(rec.Body.String()) != tc.body {
			t.Errorf("%s: %d %q %q", tc.path, rec.Code, rec.Body, cache)
		}
	}
}

// TestSPARoutes: daftar rute di server dan di router harus sama.
func TestSPARoutes(t *testing.T) {
	src, err := os.ReadFile("../../../web-react/src/routes.tsx")
	if err != nil {
		t.Skip("folder web-react/ tidak ada")
	}
	want := map[string]bool{"/{$}": true}
	re := regexp.MustCompile(`path: "([a-z/:]+)"`)
	for _, m := range re.FindAllStringSubmatch(string(src), -1) {
		want["/"+strings.Replace(m[1], ":id", "{id}", 1)] = true
	}
	for _, route := range spaRoutes {
		if !want[route] {
			t.Errorf("%s tidak dikenal router", route)
		}
		delete(want, route)
	}
	for route := range want {
		t.Errorf("%s tidak dikenal server", route)
	}
}

func TestOldEventPage(t *testing.T) {
	h := newTestApp(t)
	for query, want := range map[string]string{
		"?id=3": "/app/events/3", "": "/app/",
		"?id=//jahat.example": "/app/",
	} {
		rec := do(h, "GET", "/app/event.html"+query, "", nil)
		if got := rec.Header().Get("Location"); got != want {
			t.Errorf("%q dialihkan ke %q", query, got)
		}
	}
}
