package web

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"tiketkampus/internal/event"
)

// contains memeriksa bahwa halaman memuat semua potongan want.
func contains(t *testing.T, name, body string, want ...string) {
	t.Helper()
	for _, s := range want {
		if !strings.Contains(body, s) {
			t.Errorf("%s tidak memuat %q", name, s)
		}
	}
}

func TestListPage(t *testing.T) {
	h := newTestApp(t)
	rec := do(h, "GET", "/", "", nil)
	contains(t, "beranda", rec.Body.String(),
		`<a href="/events/1">Seminar Nasional Teknologi Web</a>`,
		"mulai Rp25.000", "12 Februari 2027, 13.00 WIB",
		`rel="canonical" href="https://tiket.kampus.example/"`)
	if c := rec.Header().Get("Cache-Control"); c != "public, max-age=10, "+
		"stale-while-revalidate=50" {
		t.Errorf("Cache-Control = %q", c)
	}

	body := do(h, "GET", "/?q=konser", "", nil).Body.String()
	contains(t, "pencarian", body, "Konser Amal", `value="konser"`,
		"noindex")
	if strings.Contains(body, "Seminar") {
		t.Error("pencarian memuat acara yang tidak cocok")
	}
	// Kata kunci adalah masukan pengguna: harus di-escape.
	body = do(h, "GET", "/?q=%3Cb%3E", "", nil).Body.String()
	if strings.Contains(body, "<b>") {
		t.Error("kata kunci tidak di-escape")
	}
	if rec = do(h, "GET", "/?cursor=x", "", nil); rec.Code != 400 {
		t.Errorf("cursor rusak: %d", rec.Code)
	}
}

func TestDetailPage(t *testing.T) {
	h := newTestApp(t)
	body := do(h, "GET", "/events/1", "", nil).Body.String()
	contains(t, "detail", body, "<title>Seminar Nasional Teknologi Web",
		`data-ticket="1">sisa 200<`, `href="/app/events/1"`,
		`content="https://tiket.kampus.example/static/posters/1.svg"`)

	// Data terstruktur harus tetap JSON yang sah.
	_, rest, _ := strings.Cut(body, `<script type="application/ld+json">`)
	text, _, _ := strings.Cut(rest, "</script>")
	var ld struct {
		Name, StartDate string
		Offers          []struct{ Price int }
	}
	if err := json.Unmarshal([]byte(text), &ld); err != nil {
		t.Fatalf("JSON-LD: %v\n%s", err, text)
	}
	if ld.StartDate != "2027-01-15T09:00:00+07:00" || len(ld.Offers) != 2 {
		t.Errorf("JSON-LD = %+v", ld)
	}

	past := do(h, "GET", "/events/4", "", nil).Body.String()
	if strings.Contains(past, "Pesan tiket") {
		t.Error("acara yang sudah lewat masih dapat dipesan")
	}
	for _, path := range []string{"/events/99", "/events/x"} {
		rec := do(h, "GET", path, "", nil)
		if rec.Code != 404 || rec.Header().Get("Cache-Control") != "" {
			t.Errorf("%s: %d %v", path, rec.Code, rec.Header())
		}
	}
}

// TestPublicPagesIgnoreSession: halaman publik boleh disimpan cache
// bersama, jadi isinya dan header-nya tidak bergantung pada sesi.
func TestPublicPagesIgnoreSession(t *testing.T) {
	h := newTestApp(t)
	rina := login(t, h, "rina@mhs.example")
	stale := &http.Cookie{Name: "sesi", Value: "sudah-basi"}
	for _, path := range []string{"/", "/events/1", "/api/v1/events"} {
		guest := do(h, "GET", path, "", nil).Body.String()
		for _, c := range []*http.Cookie{rina, stale} {
			rec := do(h, "GET", path, "", c)
			if rec.Body.String() != guest {
				t.Errorf("%s berbeda untuk %s", path, c.Value[:5])
			}
			if s := rec.Header().Get("Set-Cookie"); s != "" {
				t.Errorf("%s dapat di-cache bersama %q", path, s)
			}
		}
	}
}

func TestHarga(t *testing.T) {
	types := func(v ...int) (out []event.TicketType) {
		for i := 0; i < len(v); i += 2 {
			out = append(out, event.TicketType{Price: v[i], Left: v[i+1]})
		}
		return out
	}
	for want, in := range map[string][]event.TicketType{
		"":               nil,
		"Habis":          types(50000, 0),
		"Gratis":         types(0, 5, 50000, 5),
		"Rp1.250.000":    types(25000, 0, 1250000, 3),
		"mulai Rp25.000": types(50000, 1, 25000, 2),
		"mulai Rp1.000":  types(1000, 1, 2000, 1),
	} {
		if got := harga(in); got != want {
			t.Errorf("harga(%v) = %q, seharusnya %q", in, got, want)
		}
	}
}

// TestSharedStylesheet: static/style.css adalah salinan web/style.css.
// Perbarui dengan go generate ./internal/web.
func TestSharedStylesheet(t *testing.T) {
	want, err := os.ReadFile("../../../web/style.css")
	if err != nil {
		t.Skip("folder web/ tidak ada")
	}
	got, _ := assets.ReadFile("static/style.css")
	if string(got) != string(want) {
		t.Error("style.css berbeda; jalankan go generate ./internal/web")
	}
}
