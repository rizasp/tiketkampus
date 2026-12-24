package web

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/order"
)

// idempotencyKey membaca header Idempotency-Key. Menurut draf IETF,
// nilainya String Structured Field (bertanda kutip); nilai tanpa kutip
// juga diterima karena banyak klien mengirimnya seperti itu.
// Header yang dikirim tetapi kosong ditolak: klien mengira dirinya
// terlindung, padahal tidak.
func idempotencyKey(r *http.Request) (string, error) {
	sent := len(r.Header["Idempotency-Key"]) > 0
	v := r.Header.Get("Idempotency-Key")
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		v = v[1 : len(v)-1]
	}
	if len(v) > 255 || sent && v == "" {
		return "", errors.New("panjang 1 sampai 255 karakter")
	}
	for _, c := range v {
		if c < 0x20 || c > 0x7e || c == '"' || c == '\\' {
			return "", errors.New("hanya karakter ASCII tercetak")
		}
	}
	return v, nil
}

// apiPlaceOrder: POST /api/v1/orders. Dengan Idempotency-Key, klien
// boleh mengulang request yang responsnya tidak sampai tanpa takut
// memesan dua kali; pesanan lama dikirim ulang dengan status yang sama.
func (a *App) apiPlaceOrder(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	key, err := idempotencyKey(r)
	if err != nil {
		writeProblem(w, r, pBadRequest, "Idempotency-Key: "+err.Error())
		return
	}
	var in order.PlaceInput
	if !decodeJSON(w, r, &in, "") {
		return
	}

	queued, err := a.Orders.Queued(r.Context(), in.TicketTypeID)
	if err == nil && queued {
		a.enqueueOrder(w, r, u, in, key)
		return
	}
	// Jenis tiket yang tidak dikenal ditolak Place dengan rinciannya.
	o, err := a.Orders.Place(r.Context(), u.ID, in, key)
	observe.Orders.WithLabelValues(orderResult(o, err)).Inc()
	if err != nil {
		a.placeError(w, r, err)
		return
	}
	if o.Replayed {
		w.Header().Set("Idempotent-Replayed", "true")
	}
	w.Header().Set("Location", fmt.Sprintf("/api/v1/orders/%d", o.ID))
	writeJSON(w, http.StatusCreated, o)
}

// orderResult menamai hasil sebuah percobaan untuk metrik.
func orderResult(o order.Order, err error) string {
	switch {
	case o.Replayed:
		return "ulang"
	case err == nil:
		return "berhasil"
	case errors.Is(err, order.ErrSoldOut):
		return "habis"
	case errors.Is(err, order.ErrPersonLimit),
		errors.Is(err, order.ErrSalesClosed),
		errors.Is(err, order.ErrKeyReused),
		errors.Is(err, order.ErrTicketTypeNotFound),
		errors.As(err, new(order.ValidationError)):
		return "ditolak"
	}
	return "gagal"
}

// placeError menerjemahkan penolakan pesanan menjadi problem+json.
func (a *App) placeError(w http.ResponseWriter, r *http.Request,
	err error) {
	var verr order.ValidationError
	switch {
	case errors.As(err, &verr):
		writeValidation(w, r, verr)
	case errors.Is(err, order.ErrKeyReused):
		writeProblem(w, r, pKeyReused,
			"Buat Idempotency-Key baru untuk setiap pesanan baru.")
	case errors.Is(err, order.ErrTicketTypeNotFound):
		writeValidation(w, r, map[string]string{
			"ticket_type_id": "jenis tiket tidak ditemukan"})
	case errors.Is(err, order.ErrSoldOut):
		writeProblem(w, r, pSoldOut, "")
	case errors.Is(err, order.ErrPersonLimit):
		writeProblem(w, r, pPersonLimit, "Paling banyak "+
			strconv.Itoa(order.MaxPerPerson)+" tiket sejenis per orang.")
	case errors.Is(err, order.ErrSalesClosed):
		writeProblem(w, r, pSalesClosed, "Acara sudah dimulai.")
	default:
		a.serverError(w, r, err)
	}
}

// Cursor pesanan cukup berisi ID pesanan terakhir, tetapi tetap
// dikodekan agar klien memperlakukannya sebagai nilai buram (opaque).
func encodeOrderCursor(id int) string {
	return base64.RawURLEncoding.EncodeToString([]byte("o" +
		strconv.Itoa(id)))
}

func decodeOrderCursor(c string) (int, bool) {
	b, err := base64.RawURLEncoding.DecodeString(c)
	s, ok := strings.CutPrefix(string(b), "o")
	n, err2 := strconv.Atoi(s)
	return n, err == nil && ok && err2 == nil && n > 0
}

// apiMyOrders: GET /api/v1/orders, pesanan milik sendiri, terbaru dulu.
func (a *App) apiMyOrders(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	limit, ok := queryLimit(w, r, order.MaxLimit)
	if !ok {
		return
	}
	before := 0
	if c := r.URL.Query().Get("cursor"); c != "" {
		if before, ok = decodeOrderCursor(c); !ok {
			badParameter(w, r, "cursor", "gunakan nilai dari field next")
			return
		}
	}
	orders, next, err := a.Orders.ByUser(r.Context(), u.ID, before, limit)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	page := Collection[order.Order]{Items: orders}
	if page.Items == nil {
		page.Items = []order.Order{}
	}
	if next != 0 {
		page.Next = nextURL(r, encodeOrderCursor(next))
	}
	w.Header().Set("Cache-Control", "no-store") // data pribadi
	writeJSON(w, http.StatusOK, page)
}

// apiGetOrder: GET /api/v1/orders/{id}. Pemilik pesanan ada di dalam
// query (BOLA): pesanan orang lain tidak pernah dibaca dari basis data.
func (a *App) apiGetOrder(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	id, ok := pathID(w, r, "Pesanan")
	if !ok {
		return
	}
	o, err := a.Orders.Get(r.Context(), id, u.ID)
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		writeProblem(w, r, pNotFound, "Pesanan tidak ditemukan")
	case err != nil:
		a.serverError(w, r, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, o)
	}
}

func (a *App) apiCancelOrder(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	id, ok := pathID(w, r, "Pesanan")
	if !ok {
		return
	}
	err := a.Orders.Cancel(r.Context(), id, u.ID)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, order.ErrOrderNotFound):
		// Pesanan orang lain dijawab sama dengan pesanan yang tidak
		// ada, agar ID pesanan orang lain tidak dapat ditebak.
		writeProblem(w, r, pNotFound, "Pesanan tidak ditemukan")
	case errors.Is(err, order.ErrNotCancellable):
		writeProblem(w, r, pNotCancellable,
			"Pesanan ini sudah dibayar atau sudah berakhir.")
	default:
		a.serverError(w, r, err)
	}
}
