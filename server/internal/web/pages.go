package web

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"tiketkampus/internal/event"
)

//go:generate cp ../../../web/style.css static/style.css
//go:generate cp -r ../../../web/public/posters static/

var wib = time.FixedZone("WIB", 7*60*60)

var bulan = [...]string{"Januari", "Februari", "Maret", "April", "Mei",
	"Juni", "Juli", "Agustus", "September", "Oktober", "November",
	"Desember"}

func hari(t time.Time) string {
	t = t.In(wib)
	return fmt.Sprintf("%d %s %d", t.Day(), bulan[t.Month()-1], t.Year())
}

func tanggal(t time.Time) string {
	return hari(t) + t.In(wib).Format(", 15.04 WIB")
}

func iso(t time.Time) string { return t.In(wib).Format(time.RFC3339) }

// rupiah menulis 50000 sebagai Rp50.000 dan 0 sebagai Gratis.
func rupiah(n int) string {
	if n == 0 {
		return "Gratis"
	}
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return "Rp" + s
}

func sisa(left int) string {
	if left == 0 {
		return "habis"
	}
	return fmt.Sprintf("sisa %d", left)
}

// harga adalah teks di kartu: harga termurah yang masih tersedia.
// Aturannya sama dengan priceLabel di web/src/events.ts.
func harga(types []event.TicketType) string {
	lowest, available := 0, 0
	for _, t := range types {
		if t.Left > 0 {
			if available == 0 || t.Price < lowest {
				lowest = t.Price
			}
			available++
		}
	}
	switch {
	case len(types) == 0:
		return ""
	case available == 0:
		return "Habis"
	case available > 1 && lowest > 0:
		return "mulai " + rupiah(lowest)
	}
	return rupiah(lowest)
}

// poster mengembalikan URL poster, atau "" bila acara tidak punya.
func poster(e event.Event) string {
	if e.PosterKey != "" {
		return fmt.Sprintf("/api/v1/events/%d/poster", e.ID)
	}
	name := fmt.Sprintf("static/posters/%d.svg", e.ID)
	if _, err := fs.Stat(assets, name); err != nil {
		return ""
	}
	return "/" + name
}

var pages = func() map[string]*template.Template {
	base := template.Must(template.New("").
		Funcs(template.FuncMap{"tanggal": tanggal, "hari": hari, "iso": iso,
			"rupiah": rupiah, "sisa": sisa, "harga": harga,
			"poster": poster}).
		ParseFS(assets, "templates/layout.html"))
	m := map[string]*template.Template{}
	for _, n := range []string{"list.html", "detail.html", "error.html",
		"privacy.html", "unsubscribe.html"} {
		t := template.Must(base.Clone())
		m[n] = template.Must(t.ParseFS(assets, "templates/"+n))
	}
	return m
}()

func (a *App) render(w http.ResponseWriter, r *http.Request, status int,
	page string, data any) {
	var buf bytes.Buffer
	err := pages[page].ExecuteTemplate(&buf, "layout", data)
	if err != nil {
		a.Log.ErrorContext(r.Context(), "render", "page", page, "err", err)
		http.Error(w, "Terjadi kesalahan di server",
			http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status == http.StatusOK {
		cachePublic(w) // tidak memuat data pribadi
	}
	w.WriteHeader(status)
	buf.WriteTo(w)
}

const eventsPerPage = 24

type listPage struct {
	Query     string
	Canonical string
	Events    []event.Event
	Next      string // tautan ke acara berikutnya, atau ""
}

// pageListEvents: GET /?q=&cursor=. Pencarian adalah form GET biasa,
// sehingga berjalan tanpa JavaScript dan hasilnya punya alamat.
func (a *App) pageListEvents(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var after *event.Position
	if c := r.URL.Query().Get("cursor"); c != "" {
		var err error
		if after, err = decodeCursor(c, q); err != nil {
			a.render(w, r, http.StatusBadRequest, "error.html",
				"Tautan halaman ini tidak berlaku lagi.")
			return
		}
	}
	events, next, err := a.Events.List(r.Context(), q, after,
		eventsPerPage)
	if unstorable(err) {
		a.render(w, r, http.StatusBadRequest, "error.html",
			"Pencarian ini memuat karakter terlarang.")
		return
	}
	if err != nil {
		a.Log.ErrorContext(r.Context(), "daftar acara", "err", err)
		a.render(w, r, http.StatusInternalServerError, "error.html",
			"Daftar acara sedang tidak dapat dimuat.")
		return
	}

	page := listPage{Query: q, Canonical: a.BaseURL + "/", Events: events}
	if next != nil {
		v := url.Values{"cursor": {encodeCursor(*next, q)}}
		if q != "" {
			v.Set("q", q)
		}
		page.Next = "/?" + v.Encode()
	}
	if after != nil { // halaman lanjutan berisi acara yang berbeda
		page.Canonical += "?cursor=" + r.URL.Query().Get("cursor")
	}
	a.render(w, r, http.StatusOK, "list.html", page)
}

type detailPage struct {
	event.Event
	Canonical string
	Image     string // URL absolut poster, atau ""
	OrderURL  string // "" bila tiket tidak dapat dipesan
	Started   bool
	JSONLD    any
	Others    []event.Event
}

func (a *App) pageShowEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		a.render(w, r, http.StatusNotFound, "error.html",
			"Acara tidak ditemukan.")
		return
	}
	e, err := a.Events.Get(r.Context(), id)
	switch {
	case errors.Is(err, event.ErrNotFound):
		a.render(w, r, http.StatusNotFound, "error.html",
			"Acara tidak ditemukan.")
		return
	case err != nil:
		a.Log.ErrorContext(r.Context(), "detail acara", "err", err)
		a.render(w, r, http.StatusInternalServerError, "error.html",
			"Acara sedang tidak dapat dimuat.")
		return
	}
	page := detailPage{Event: e, Started: a.Events.Started(e),
		Canonical: fmt.Sprintf("%s/events/%d", a.BaseURL, e.ID)}
	if p := poster(e); p != "" {
		page.Image = a.BaseURL + p
	}
	if h := harga(e.TicketTypes); a.WebDir != "" && !page.Started &&
		h != "" && h != "Habis" {
		page.OrderURL = fmt.Sprintf("/app/events/%d", e.ID)
	}
	page.JSONLD = eventLD(page)

	// Pelengkap: bila gagal, halaman utamanya tetap berguna.
	others, _, err := a.Events.List(r.Context(), "", nil, 4)
	if err != nil {
		a.Log.WarnContext(r.Context(), "acara lain", "err", err)
	}
	for _, o := range others {
		if o.ID != e.ID && len(page.Others) < 3 {
			page.Others = append(page.Others, o)
		}
	}
	a.render(w, r, http.StatusOK, "detail.html", page)
}

// attendance: semua acara TiketKampus berlangsung di tempatnya.
const attendance = "https://schema.org/OfflineEventAttendanceMode"

// eventLD menyusun data terstruktur schema.org/Event. html/template
// menulisnya sebagai JSON yang aman di dalam <script>.
func eventLD(p detailPage) map[string]any {
	offers := []map[string]any{}
	for _, t := range p.TicketTypes {
		stock := "https://schema.org/InStock"
		if t.Left == 0 {
			stock = "https://schema.org/SoldOut"
		}
		offers = append(offers, map[string]any{"@type": "Offer",
			"name": t.Name, "price": t.Price, "priceCurrency": "IDR",
			"availability": stock, "url": p.Canonical})
	}
	ld := map[string]any{"@context": "https://schema.org",
		"@type": "Event", "@id": p.Canonical, "url": p.Canonical,
		"name": p.Title, "startDate": iso(p.StartsAt),
		"eventStatus":         "https://schema.org/EventScheduled",
		"eventAttendanceMode": attendance,
		"description":         p.Description, "offers": offers,
		"location": map[string]any{"@type": "Place", "name": p.Venue,
			"address": p.Venue}}
	if p.Image != "" {
		ld["image"] = p.Image
	}
	return ld
}
