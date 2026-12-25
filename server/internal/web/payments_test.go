package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// fakePayment meniru layanan pembayaran.
type fakePayment struct{ err error }

func (f fakePayment) Page(_ context.Context, orderID, amount int,
	back string) (string, error) {
	return fmt.Sprintf("https://bayar.example/bayar?order=%d&amount=%d"+
		"&return=%s", orderID, amount, url.QueryEscape(back)), f.err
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
			if page.URL != "https://bayar.example/bayar?order=7&amount="+
				"0&return=https%3A%2F%2Ftiket.kampus.example%2Fapp"+
				"%2Ftickets" {
				t.Errorf("halaman bayar = %s", page.URL)
			}
		}
	}
}

// Layanan pembayaran mati: pengguna diberi tahu, dan bagian lain dari
// aplikasi tetap melayani.
func TestPaymentServiceDown(t *testing.T) {
	h := newTestApp(t, func(a *App) {
		a.Payment = fakePayment{errors.New("connection refused")}
	})
	rina := login(t, h, "rina@mhs.example")
	rec := do(h, "POST", "/api/v1/orders/7/payment", "", rina)
	if rec.Code != 503 || rec.Header().Get("Retry-After") != "10" ||
		strings.Contains(rec.Body.String(), "refused") {
		t.Errorf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
	rec = do(h, "GET", "/api/v1/orders/7", "", rina)
	if rec.Code != 200 {
		t.Errorf("pesanan ikut tidak dapat dibuka: %d", rec.Code)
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
