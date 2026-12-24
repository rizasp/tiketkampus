package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"tiketkampus/internal/order"
	"tiketkampus/internal/payment"
)

// fakePayments: hanya pesanan 7 yang ada.
type fakePayments struct{}

func (fakePayments) Pay(_ context.Context, p order.Payment) (bool,
	error) {
	if p.OrderID != 7 || p.ID == "" || p.Amount != 50000 {
		return false, order.ErrOrderNotFound
	}
	return false, nil
}

func TestPayAndExtend(t *testing.T) {
	h := newTestApp(t)
	rina := login(t, h, "rina@mhs.example")
	admin := login(t, h, "admin@tk.example")
	for _, tc := range []struct {
		path string
		c    *http.Cookie
		want int
	}{
		{"/api/v1/orders/7/payment", rina, 201},
		{"/api/v1/orders/8/payment", rina, 404},
		{"/api/v1/orders/7/payment", nil, 401},
		{"/api/v1/orders/7/extend", rina, 200},
		{"/api/v1/orders/8/extend", rina, 404},
		{"/api/v1/orders/7/extend", admin, 409},
	} {
		rec := do(h, "POST", tc.path, "", tc.c)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s", tc.path, rec.Code, rec.Body)
		}
		if rec.Code == 201 {
			var page struct{ URL string }
			json.NewDecoder(rec.Body).Decode(&page)
			u, _ := url.Parse(page.URL)
			if u.Host != "bayar.example" ||
				!(payment.Config{Secret: pw}).ValidPage(u.Query()) {
				t.Errorf("halaman bayar = %s", page.URL)
			}
		}
	}
}

func TestPaymentWebhook(t *testing.T) {
	h := newTestApp(t)
	body := `{"type":"payment.succeeded",` +
		`"data":{"order_id":7,"amount":50000}}`
	for _, tc := range []struct {
		name, secret, body string
		want               int
	}{
		{"sah", pw, body, 204},
		{"rahasia salah", "tebakan", body, 403},
		{"pesanan tidak ada", pw,
			strings.Replace(body, "7", "9", 1), 404},
		{"jenis lain", pw, `{"type":"payment.pending",` +
			`"data":{"order_id":9,"amount":1}}`, 204},
		{"bukan JSON", pw, `{`, 400},
	} {
		hdr := http.Header{}
		payment.Config{Secret: tc.secret}.Sign(hdr, "pay_1",
			[]byte(tc.body), time.Now())
		rec := do(h, "POST", "/api/v1/payments/webhook", tc.body, nil,
			"webhook-id: "+hdr.Get("webhook-id"),
			"webhook-timestamp: "+hdr.Get("webhook-timestamp"),
			"webhook-signature: "+hdr.Get("webhook-signature"))
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
		}
	}
}

func TestOrderQueue(t *testing.T) {
	h := newTestApp(t)
	rina := login(t, h, "rina@mhs.example")
	body := `{"ticket_type_id":3,"quantity":1}`
	key := `Idempotency-Key: "k1"`
	// Klien yang belum mengenal antrean tidak diberi 202.
	for _, hdr := range [][]string{{key},
		{"Prefer: respond-async"}, {key, "Prefer: return=minimal"}} {
		rec := do(h, "POST", "/api/v1/orders", body, rina, hdr...)
		if rec.Code != 409 || !strings.Contains(rec.Body.String(),
			"problems/queue-only") {
			t.Errorf("%v: %d %s", hdr, rec.Code, rec.Body)
		}
	}
	rec := do(h, "POST", "/api/v1/orders", body, rina, key,
		"Prefer: return=minimal, Respond-Async; wait=5")
	if hdr := rec.Header(); rec.Code != 202 ||
		hdr.Get("Location") != "/api/v1/order-requests/q1" ||
		hdr.Get("Preference-Applied") != "respond-async" ||
		hdr.Get("Retry-After") != "3" {
		t.Errorf("masuk antrean: %d %v", rec.Code, rec.Header())
	}
	// Jenis tiket biasa mengabaikan Prefer.
	rec = do(h, "POST", "/api/v1/orders",
		`{"ticket_type_id":1,"quantity":1}`, rina, key,
		"Prefer: respond-async")
	if rec.Code != 201 {
		t.Errorf("tiket biasa: %d", rec.Code)
	}

	rec = do(h, "GET", "/api/v1/order-requests/q1", "", rina)
	if rec.Code != 200 || rec.Header().Get("Retry-After") != "1" {
		t.Errorf("status: %d %v", rec.Code, rec.Header())
	}
	rec = do(h, "GET", "/api/v1/order-requests/q2", "", rina)
	if rec.Header().Get("Retry-After") != "" || !strings.Contains(
		rec.Body.String(), `"problem":"sold-out"`) {
		t.Errorf("gagal: %v %s", rec.Header(), rec.Body)
	}
	other := login(t, h, "panitia@hmif.example")
	rec = do(h, "GET", "/api/v1/order-requests/q1", "", other)
	if rec.Code != 404 {
		t.Errorf("antrean orang lain: %d", rec.Code)
	}
}
