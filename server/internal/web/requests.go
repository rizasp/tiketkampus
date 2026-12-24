package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/order"
)

// prefersAsync membaca header Prefer (RFC 7240). Klien yang tidak
// mengirimnya dianggap belum mengenal jawaban 202.
func prefersAsync(r *http.Request) bool {
	for _, v := range r.Header.Values("Prefer") {
		for p := range strings.SplitSeq(v, ",") {
			p, _, _ = strings.Cut(p, ";")
			if strings.EqualFold(strings.TrimSpace(p), "respond-async") {
				return true
			}
		}
	}
	return false
}

// enqueueOrder menjawab 202: pesanannya dicatat, belum tentu berhasil.
func (a *App) enqueueOrder(w http.ResponseWriter, r *http.Request,
	u auth.User, in order.PlaceInput, key string) {
	if !prefersAsync(r) || key == "" {
		writeProblem(w, r, pQueueOnly, "Kirim Prefer: respond-async "+
			"dan Idempotency-Key, lalu ikuti Location.")
		return
	}
	q, err := a.Orders.Enqueue(r.Context(), u.ID, in, key)
	if err != nil {
		a.placeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/api/v1/order-requests/"+q.ID)
	w.Header().Set("Preference-Applied", "respond-async")
	setRetryAfter(w, q)
	writeJSON(w, http.StatusAccepted, q)
}

// apiOrderRequest: GET /api/v1/order-requests/{id}.
func (a *App) apiOrderRequest(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	q, err := a.Orders.Request(r.Context(), r.PathValue("id"), u.ID)
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeProblem(w, r, pNotFound, "Tempat antrean tidak ditemukan")
	case err != nil:
		a.serverError(w, r, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		setRetryAfter(w, q)
		writeJSON(w, http.StatusOK, q)
	}
}

// setRetryAfter meminta klien yang jauh di belakang lebih jarang
// bertanya: 1 detik di depan, sampai 10 detik di ujung antrean.
func setRetryAfter(w http.ResponseWriter, q order.Request) {
	if q.State == "queued" {
		w.Header().Set("Retry-After",
			strconv.Itoa(min(10, 1+q.Position/200)))
	}
}
