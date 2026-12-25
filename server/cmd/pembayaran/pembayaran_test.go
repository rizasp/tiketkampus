package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pb33f/libopenapi"
	validator "github.com/pb33f/libopenapi-validator"

	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/payment"
	"tiketkampus/kontrak"
)

const secret = "rahasia-gerbang-pengujian"

var quiet = slog.New(slog.DiscardHandler)

func (s *store) count(t *testing.T, where string) (n int) {
	t.Helper()
	err := s.db.QueryRow(t.Context(), "SELECT count(*) FROM "+where).
		Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestContract(t *testing.T) {
	kontrak.Sends[received](t, "payment.received")
	kontrak.Reads[decided](t, "payment.decided")
	kontrak.Reads[charge](t, "charge")
	kontrak.Sends[page](t, "charge.reply")
}

// TestWebhook memeriksa janji yang ditulis untuk webhook di openapi.yaml
// aplikasi utama. Gerbang pembayaran tidak tahu bahwa ia pindah.
func TestWebhook(t *testing.T) {
	spec, err := os.ReadFile("../../internal/web/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := libopenapi.NewDocument(spec)
	if err != nil {
		t.Fatal(err)
	}
	contract, errs := validator.NewValidator(doc)
	if errs != nil {
		t.Fatal(errs)
	}
	s := &store{dbtest.NewFrom(t, migrations)}
	h := webhook(payment.Config{Secret: secret}, s, quiet)
	news := `{"type":"payment.succeeded",` +
		`"data":{"order_id":7,"amount":50000}}`
	for _, tc := range []struct {
		name, id, secret, body string
		want                   int
	}{
		{"sah", "pay_1", secret, news, 204},
		{"kembar", "pay_1", secret, news, 204},
		{"rahasia salah", "pay_2", "tebakan", news, 403},
		{"jenis lain", "pay_3", secret, strings.Replace(news, "succeeded",
			"pending", 1), 204},
		{"bukan JSON", "pay_4", secret, `{`, 400},
	} {
		r := httptest.NewRequest("POST", "/api/v1/payments/webhook",
			strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		payment.Config{Secret: tc.secret}.Sign(r.Header, tc.id,
			[]byte(tc.body), time.Now())
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
		r.Body = io.NopCloser(bytes.NewReader([]byte(tc.body)))
		if ok, errs := contract.ValidateHttpResponse(r,
			w.Result()); !ok {
			t.Errorf("%s melanggar kontrak: %v", tc.name, errs[0])
		}
	}
	if n := s.count(t, "payments"); n != 1 {
		t.Errorf("%d pembayaran tersimpan", n)
	}
	if n := s.count(t, "outbox WHERE key = 'payment.received'"); n != 1 {
		t.Errorf("%d kabar dititipkan", n)
	}
}

func TestCharges(t *testing.T) {
	gate := payment.Config{URL: "https://bayar.example", Secret: secret}
	h := charges(gate, "token-aplikasi")
	for _, tc := range []struct {
		token, body string
		want        int
	}{
		{"token-aplikasi", `{"order_id":7,"amount":50000,"back":"x"}`, 201},
		{"token-aplikasi", `{"order_id":7}`, 400},
		{"tebakan", `{"order_id":7,"amount":50000}`, 401},
	} {
		r := httptest.NewRequest("POST", "/v1/charges",
			strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+tc.token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d %s", tc.body, w.Code, w.Body)
		}
		if w.Code == http.StatusCreated {
			var p page
			decode(t, w.Body, &p)
			u, _ := url.Parse(p.URL)
			if u.Host != "bayar.example" || !gate.ValidPage(u.Query()) {
				t.Errorf("halaman bayar = %s", p.URL)
			}
		}
	}
}

func decode(t *testing.T, r io.Reader, v any) {
	t.Helper()
	if err := json.NewDecoder(r).Decode(v); err != nil {
		t.Fatal(err)
	}
}

// TestRefund mengikuti uang yang ditolak sampai kembali: tepat sekali
// diminta berhasil, walaupun setiap pesan datang dua kali.
func TestRefund(t *testing.T) {
	s, ctx := &store{dbtest.NewFrom(t, migrations)}, t.Context()
	for _, id := range []string{"baik", "telat"} {
		if err := s.Receive(ctx, received{id, 7, 50000}); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			err := s.Decide(ctx, decided{id, id == "baik"})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	// Jawaban yang berubah pikiran tidak berlaku.
	if err := s.Decide(ctx, decided{"baik", false}); err != nil {
		t.Fatal(err)
	}
	if n := s.count(t, "outbox WHERE key = 'refund.due'"); n != 1 {
		t.Fatalf("%d pengembalian dijadwalkan", n)
	}
	var asked []string
	down := errors.New("gerbang mati")
	send := func(_ context.Context, id string, amount int) error {
		asked = append(asked, id)
		if len(asked) == 1 {
			return down
		}
		return nil
	}
	if err := s.Refund(ctx, refundDue{"telat"}, send); !errors.Is(err,
		down) {
		t.Errorf("kesalahan disembunyikan: %v", err)
	}
	for range 2 {
		if err := s.Refund(ctx, refundDue{"telat"}, send); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Refund(ctx, refundDue{"baik"}, send); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || s.count(t, "payments WHERE status = 'refunded'"+
		" AND id = 'telat'") != 1 {
		t.Errorf("gerbang diminta %v", asked)
	}
}

func TestAskAgain(t *testing.T) {
	s, ctx := &store{dbtest.NewFrom(t, migrations)}, t.Context()
	for _, id := range []string{"lama", "baru"} {
		if err := s.Receive(ctx, received{id, 7, 50000}); err != nil {
			t.Fatal(err)
		}
	}
	_, err := s.db.Exec(ctx, `UPDATE payments SET
		asked_at = now() - interval '6 minutes' WHERE id = 'lama'`)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []int{1, 0} {
		if n, err := s.AskAgain(ctx); n != want || err != nil {
			t.Errorf("ditanyakan lagi %d, %v; seharusnya %d", n, err, want)
		}
	}
}
