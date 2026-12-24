package payment

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestVerify(t *testing.T) {
	c := Config{Secret: "rahasia"}
	now := time.Now()
	body := []byte(`{"order_id":7}`)
	for _, tc := range []struct {
		name   string
		change func(http.Header) []byte
		ok     bool
	}{
		{"asli", func(http.Header) []byte { return body }, true},
		{"isi diubah", func(http.Header) []byte {
			return []byte(`{"order_id":8}`)
		}, false},
		{"id diubah", func(h http.Header) []byte {
			h.Set("webhook-id", "lain")
			return body
		}, false},
		{"rahasia lain", func(h http.Header) []byte {
			Config{Secret: "tebakan"}.Sign(h, "pay_1", body, now)
			return body
		}, false},
		{"rahasia sedang diganti", func(h http.Header) []byte {
			h.Set("webhook-signature", "v1,lama "+
				h.Get("webhook-signature"))
			return body
		}, true},
		{"rekaman lama", func(h http.Header) []byte {
			c.Sign(h, "pay_1", body, now.Add(-time.Hour))
			return body
		}, false},
	} {
		h := http.Header{}
		c.Sign(h, "pay_1", body, now)
		if err := c.Verify(h, tc.change(h), now); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func TestPageURL(t *testing.T) {
	c := Config{URL: "https://bayar.example/bayar", Secret: "rahasia"}
	u, _ := url.Parse(c.PageURL(7, 250000, "https://tiket.example/app/"))
	if !c.ValidPage(u.Query()) {
		t.Error("tautan asli ditolak")
	}
	q := u.Query()
	q.Set("amount", "1")
	if c.ValidPage(q) {
		t.Error("jumlah yang diubah diterima")
	}
}
