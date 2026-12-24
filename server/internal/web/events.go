package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
)

// eventJSON adalah representasi acara di API. PosterURL menunjuk
// endpoint poster milik API, bukan URL bertanda tangan yang berubah
// setiap saat, sehingga representasinya stabil dan ETag-nya sah.
type eventJSON struct {
	event.Event
	PosterURL string `json:"poster_url,omitempty"`
}

func toJSON(e event.Event) eventJSON {
	j := eventJSON{Event: e}
	if e.PosterKey != "" {
		j.PosterURL = fmt.Sprintf("/api/v1/events/%d/poster", e.ID)
	}
	return j
}

// eventItem adalah acara di dalam daftar, beserta jenis tiketnya.
// Detail acara tidak memuatnya: sisa kuota berubah pada setiap
// pesanan, sedangkan ETag detail hanya mengikuti versi acara.
type eventItem struct {
	eventJSON
	TicketTypes []event.TicketType `json:"ticket_types"`
}

func toItem(e event.Event) eventItem {
	types := e.TicketTypes
	if types == nil {
		types = []event.TicketType{} // "ticket_types": [], bukan null
	}
	return eventItem{toJSON(e), types}
}

// etag adalah validator kuat untuk versi acara, mis. "v3".
func etag(e event.Event) string { return fmt.Sprintf(`"v%d"`, e.Version) }

// Cursor acara berformat "1.<mikrodetik>.<id>.<sidik q>": versi
// format, posisi terakhir (waktu mulai dan ID), dan sidik kata kunci
// q. Cursor dari pencarian lain ditolak, sehingga paging tidak diam-
// diam mencampur dua daftar. Cursor tidak rahasia dan tidak perlu
// ditandatangani: memalsukannya hanya menggeser posisi di daftar
// publik. Untuk daftar privat, tambahkan HMAC seperti Program 9.1.
func encodeCursor(p event.Position, q string) string {
	s := fmt.Sprintf("1.%d.%d.%s", p.StartsAt.UnixMicro(), p.ID,
		queryPrint(q))
	return base64.RawURLEncoding.EncodeToString([]byte(s))
}

// queryPrint: 8 digit heksadesimal pertama SHA-256 dari q.
func queryPrint(q string) string {
	sum := sha256.Sum256([]byte(q))
	return hex.EncodeToString(sum[:4])
}

func decodeCursor(c, q string) (*event.Position, error) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	f := strings.Split(string(b), ".")
	if err != nil || len(f) != 4 || f[0] != "1" {
		return nil, errors.New("cursor rusak")
	}
	if f[3] != queryPrint(q) {
		return nil, errors.New("cursor milik pencarian lain")
	}
	micro, err1 := strconv.ParseInt(f[1], 10, 64)
	n, err2 := strconv.Atoi(f[2])
	if err1 != nil || err2 != nil || n < 0 {
		return nil, errors.New("cursor rusak")
	}
	return &event.Position{StartsAt: time.UnixMicro(micro), ID: n}, nil
}

// apiListEvents: GET /api/v1/events?q=...&limit=...&cursor=...
func (a *App) apiListEvents(w http.ResponseWriter, r *http.Request) {
	limit, ok := queryLimit(w, r, event.MaxLimit)
	if !ok {
		return
	}
	q := r.URL.Query().Get("q")
	if utf8.RuneCountInString(q) > 100 {
		badParameter(w, r, "q", "paling panjang 100 karakter")
		return
	}
	var after *event.Position
	if c := r.URL.Query().Get("cursor"); c != "" {
		var err error
		if after, err = decodeCursor(c, q); err != nil {
			badParameter(w, r, "cursor", err.Error()+"; ikuti field next")
			return
		}
	}
	events, next, err := a.Events.List(r.Context(), q, after, limit)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	page := Collection[eventItem]{Items: make([]eventItem, len(events))}
	for i, e := range events {
		page.Items[i] = toItem(e)
	}
	if next != nil {
		page.Next = nextURL(r, encodeCursor(*next, q))
	}
	cachePublic(w)
	writeJSON(w, http.StatusOK, page)
}

// loadEvent membaca acara dari {id}; menulis 404 atau 500 bila gagal.
func (a *App) loadEvent(w http.ResponseWriter,
	r *http.Request) (event.Event, bool) {
	id, ok := pathID(w, r, "Acara")
	if !ok {
		return event.Event{}, false
	}
	e, err := a.Events.Fresh(r.Context(), id)
	switch {
	case errors.Is(err, event.ErrNotFound):
		writeProblem(w, r, pNotFound, "Acara tidak ditemukan")
		return event.Event{}, false
	case err != nil:
		a.serverError(w, r, err)
		return event.Event{}, false
	}
	return e, true
}

// apiGetEvent mengirim acara beserta ETag. Klien yang mengirim
// If-None-Match dengan ETag yang masih berlaku mendapat 304 (Bab 3).
func (a *App) apiGetEvent(w http.ResponseWriter, r *http.Request) {
	e, ok := a.loadEvent(w, r)
	if !ok {
		return
	}
	// Isinya sama untuk semua orang. Browser selalu bertanya ulang, dan
	// CDN boleh menjawabnya sendiri selama lima detik.
	cacheControl(w, "public, max-age=0, s-maxage=5")
	w.Header().Set("ETag", etag(e))
	if r.Header.Get("If-None-Match") == etag(e) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(e))
}

// managedEvent memuat acara dari path dan memeriksa hak u atasnya.
// Acara milik orang lain dijawab 404, sama dengan acara yang tidak
// ada, agar penyelenggara lain tidak dapat memetakan ID acara.
func (a *App) managedEvent(w http.ResponseWriter, r *http.Request,
	u auth.User) (event.Event, bool) {
	e, ok := a.loadEvent(w, r)
	if ok && !canManage(u, e) {
		a.security(r, "authz_fail")
		writeProblem(w, r, pNotFound, "Acara tidak ditemukan")
		return event.Event{}, false
	}
	return e, ok
}

// canManage: admin boleh mengelola semua acara, penyelenggara hanya
// acaranya sendiri. Peran saja tidak cukup; kepemilikan juga diperiksa.
func canManage(u auth.User, e event.Event) bool {
	return u.Role == auth.Admin ||
		(u.Role == auth.Organizer && e.OrganizerID == u.ID)
}

// apiPatchEvent mengubah sebagian field acara (JSON Merge Patch).
// If-Match wajib: tanpa itu, dua penyunting dapat saling menimpa
// perubahan tanpa sadar (lost update).
func (a *App) apiPatchEvent(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	e, ok := a.managedEvent(w, r, u)
	if !ok {
		return
	}
	version, ok := ifMatch(w, r, e)
	if !ok {
		return
	}
	var p event.Patch
	if !decodeMergePatch(w, r, &p) {
		return
	}
	e, err := a.Events.Update(r.Context(), e.ID, version, p)
	if err != nil {
		a.updateError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(e))
	writeJSON(w, http.StatusOK, toJSON(e))
}

// decodeMergePatch membaca JSON Merge Patch (RFC 7396). Di format ini
// null berarti "hapus field ini". Semua field acara wajib ada, jadi
// null ditolak 422, bukan diam-diam diabaikan.
func decodeMergePatch(w http.ResponseWriter, r *http.Request,
	p *event.Patch) bool {
	var raw map[string]json.RawMessage
	if !decodeJSON(w, r, &raw, "application/merge-patch+json") {
		return false
	}
	if len(raw) == 0 {
		writeProblem(w, r, pBadRequest, "Tidak ada field yang diubah.")
		return false
	}
	// Field yang tidak dikenal tetap 400, seperti di decodeJSON.
	b, _ := json.Marshal(raw)
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(p); err != nil {
		writeProblem(w, r, pBadRequest,
			strings.TrimPrefix(err.Error(), "json: "))
		return false
	}
	errs := map[string]string{}
	for k, v := range raw {
		if string(v) == "null" {
			errs[k] = "field wajib; tidak dapat dihapus dengan null"
		}
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return false
	}
	return true
}

func (a *App) apiTicketTypes(w http.ResponseWriter, r *http.Request) {
	// Pastikan acaranya ada agar jawaban untuk ID salah adalah 404,
	// bukan daftar kosong.
	e, ok := a.loadEvent(w, r)
	if !ok {
		return
	}
	types, err := a.Orders.TicketTypes(r.Context(), e.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store") // sisa kuota berubah
	writeJSON(w, http.StatusOK, ticketTypeList(types))
}

// ticketTypeList juga dipakai apiTicketTypesStream.
func ticketTypeList(types []order.TicketType) Collection[order.TicketType] {
	if types == nil {
		types = []order.TicketType{} // "items": [], bukan null
	}
	return Collection[order.TicketType]{Items: types}
}
