package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const (
	streamBeat  = 20 * time.Second // di bawah batas diam kebanyakan proxy
	streamWrite = 10 * time.Second // paling lama untuk satu kiriman
)

// apiTicketTypesStream: GET /api/v1/events/{id}/ticket-types/stream.
// Server-sent events; setiap pesan adalah keadaan lengkap, berbentuk
// sama dengan jawaban listTicketTypes.
func (a *App) apiTicketTypesStream(w http.ResponseWriter,
	r *http.Request) {
	e, ok := a.loadEvent(w, r)
	if !ok {
		return
	}
	if a.Stock == nil {
		writeProblem(w, r, pUnavailable, "Siaran stok dimatikan.")
		return
	}
	watcher, err := a.Stock.Watch(e.ID)
	if err != nil {
		w.Header().Set("Retry-After", "30")
		writeProblem(w, r, pUnavailable, "Siaran stok sedang penuh.")
		return
	}
	defer a.Stock.Leave(watcher)
	r = withoutDeadline(r)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx: teruskan tanpa ditahan
	rc := http.NewResponseController(w)
	send := func(format string, args ...any) bool {
		// Menggantikan WriteTimeout: batasnya per kiriman, bukan
		// untuk seluruh respons yang memang tidak pernah selesai.
		rc.SetWriteDeadline(time.Now().Add(streamWrite))
		_, err := fmt.Fprintf(w, format, args...)
		return err == nil && rc.Flush() == nil
	}

	beat := time.NewTicker(streamBeat)
	defer beat.Stop()
	alive := send("retry: 3000\n\n")
	for alive {
		select {
		case types, open := <-watcher.C:
			if !open {
				return // server berhenti; browser menyambung lagi
			}
			data, err := json.Marshal(ticketTypeList(types))
			alive = err == nil && send("data: %s\n\n", data)
		case <-beat.C:
			alive = send(": masih tersambung\n\n")
		case <-r.Context().Done():
			return
		}
	}
}
