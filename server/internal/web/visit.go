package web

import (
	"encoding/json"
	"net/http"
)

// visit: POST /kunjungan. Tidak ada yang dibaca selain dua teks di
// badannya; alamat IP dan cookie tidak sampai ke hitungan.
func (a *App) visit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Page string `json:"page"`
		From string `json:"from"`
	}
	body := http.MaxBytesReader(w, r.Body, 512)
	if json.NewDecoder(body).Decode(&in) != nil {
		http.Error(w, "Bukan kunjungan.", http.StatusBadRequest)
		return
	}
	if a.Visits != nil {
		a.Visits.Add(in.Page, in.From)
	}
	w.WriteHeader(http.StatusNoContent)
}
