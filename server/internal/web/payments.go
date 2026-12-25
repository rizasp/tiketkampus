package web

import (
	"errors"
	"net/http"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/order"
)

// apiPay: POST /api/v1/orders/{id}/payment memberi alamat halaman bayar.
func (a *App) apiPay(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	id, ok := pathID(w, r, "Pesanan")
	if !ok {
		return
	}
	if a.Payment == nil {
		writeProblem(w, r, pUnavailable, "Pembayaran dimatikan.")
		return
	}
	o, err := a.Orders.Get(r.Context(), id, u.ID)
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeProblem(w, r, pNotFound, "Pesanan tidak ditemukan")
	case err != nil:
		a.serverError(w, r, err)
	case o.Status != "pending" || o.Deadline.ExpiresIn == 0:
		writeProblem(w, r, pNotPayable, "")
	default:
		url, err := a.Payment.Page(r.Context(), o.ID, o.Total,
			a.BaseURL+"/app/tickets")
		if err != nil { // layanan lain mati bukan alasan untuk ikut mati
			a.Log.ErrorContext(r.Context(), "halaman bayar", "err", err)
			w.Header().Set("Retry-After", "10")
			writeProblem(w, r, pUnavailable, "Pembayaran sedang tidak "+
				"dapat dihubungi. Kursimu tetap ditahan.")
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"url": url})
	}
}

// apiExtend: POST /api/v1/orders/{id}/extend.
func (a *App) apiExtend(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	id, ok := pathID(w, r, "Pesanan")
	if !ok {
		return
	}
	o, err := a.Orders.Extend(r.Context(), id, u.ID)
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeProblem(w, r, pNotFound, "Pesanan tidak ditemukan")
	case errors.Is(err, order.ErrNotExtendable):
		writeProblem(w, r, pNotExtendable, "")
	case err != nil:
		a.serverError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, o)
	}
}
