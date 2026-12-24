package web

import (
	"errors"
	"net/http"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/event"
)

// apiGetInfo: GET /api/v1/events/{id}/info, tanya-jawab dari panitia.
func (a *App) apiGetInfo(w http.ResponseWriter, r *http.Request) {
	e, ok := a.loadEvent(w, r)
	if !ok {
		return
	}
	items, err := a.Events.Info(r.Context(), e.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(e))
	w.Header().Set("Cache-Control", "no-cache")
	writeJSON(w, http.StatusOK, Collection[event.Info]{Items: items})
}

// apiPutInfo mengganti seluruh tanya-jawab sebuah acara. If-Match
// memakai versi acaranya, sama seperti PATCH (Subbab 10.6).
func (a *App) apiPutInfo(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	e, ok := a.managedEvent(w, r, u)
	if !ok {
		return
	}
	version, ok := ifMatch(w, r, e)
	if !ok {
		return
	}
	var in struct {
		Items []event.Info `json:"items"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	if in.Items == nil { // lupa mengirim bukan berarti hapus semua
		writeValidation(w, r, map[string]string{"items": "wajib diisi"})
		return
	}
	e, err := a.Events.SetInfo(r.Context(), e.ID, version, in.Items)
	if err != nil {
		a.updateError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(e))
	writeJSON(w, http.StatusOK, Collection[event.Info]{Items: in.Items})
}

// ifMatch membaca versi yang dikenal klien dari header If-Match.
func ifMatch(w http.ResponseWriter, r *http.Request,
	e event.Event) (int, bool) {
	switch match := r.Header.Get("If-Match"); match {
	case "":
		writeProblem(w, r, pNeedIfMatch,
			"Kirim ETag dari GET acara ini di header If-Match.")
		return 0, false
	case "*", etag(e): // "*" berarti versi apa pun
		return e.Version, true
	default:
		return -1, true // ETag lama atau asing tidak pernah cocok
	}
}

// updateError menerjemahkan kegagalan mengubah acara.
func (a *App) updateError(w http.ResponseWriter, r *http.Request,
	err error) {
	var verr event.ValidationError
	switch {
	case errors.As(err, &verr):
		writeValidation(w, r, verr)
	case errors.Is(err, event.ErrVersionMismatch):
		writeProblem(w, r, pStale,
			"Ambil ulang acara ini, lalu terapkan perubahan lagi.")
	case errors.Is(err, event.ErrNotFound): // dihapus di antara dua query
		writeProblem(w, r, pNotFound, "Acara tidak ditemukan")
	default:
		a.serverError(w, r, err)
	}
}
