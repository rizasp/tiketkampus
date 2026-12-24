package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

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
	if a.Payment.URL == "" {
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
		writeJSON(w, http.StatusCreated, map[string]string{
			"url": a.Payment.PageURL(o.ID, o.Total,
				a.BaseURL+"/app/tickets")})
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

// apiPaymentWebhook menerima kabar dari gerbang pembayaran. Jawaban 2xx
// berarti "sudah kami simpan"; selain itu gerbang mengirimnya lagi.
func (a *App) apiPaymentWebhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
	if err != nil || a.Payment.Secret == "" ||
		a.Payment.Verify(r.Header, body, time.Now()) != nil {
		a.security(r, "payment_signature_fail")
		writeProblem(w, r, pForbidden, "Tanda tangan tidak sah.")
		return
	}
	var in struct {
		Type string `json:"type"`
		Data struct {
			OrderID int `json:"order_id"`
			Amount  int `json:"amount"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		writeProblem(w, r, pBadRequest, "JSON rusak.")
		return
	}
	if in.Type == "payment.succeeded" { // jenis lain diterima, diabaikan
		id := r.Header.Get("webhook-id")
		refund, err := a.Payments.Pay(r.Context(), order.Payment{ID: id,
			OrderID: in.Data.OrderID, Amount: in.Data.Amount})
		if errors.Is(err, order.ErrOrderNotFound) {
			writeProblem(w, r, pNotFound, "Pesanan tidak ditemukan")
			return
		} else if err != nil {
			a.serverError(w, r, err)
			return
		}
		if refund {
			a.Log.WarnContext(r.Context(),
				"pembayaran harus dikembalikan", "payment", id,
				"order", in.Data.OrderID)
		}
	}
	w.WriteHeader(http.StatusNoContent)
}
