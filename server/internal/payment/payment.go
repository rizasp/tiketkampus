// Package payment menghubungkan TiketKampus dengan gerbang pembayaran:
// tautan menuju halaman bayar, dan webhook yang datang sesudahnya.
package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	URL    string // halaman bayar milik gerbang; kosong = dimatikan
	Secret string // rahasia bersama untuk tanda tangan
}

func (c Config) sign(text string) string {
	mac := hmac.New(sha256.New, []byte(c.Secret))
	mac.Write([]byte(text))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (c Config) valid(text, signature string) bool {
	return hmac.Equal([]byte(signature), []byte(c.sign(text)))
}

// PageURL membuat tautan halaman bayar. Jumlahnya ditandatangani:
// pembeli dapat melihat alamat ini, tetapi tidak dapat mengubahnya.
func (c Config) PageURL(orderID, amount int, back string) string {
	q := url.Values{"order": {strconv.Itoa(orderID)},
		"amount": {strconv.Itoa(amount)}, "back": {back}}
	q.Set("signature", c.sign(q.Encode()))
	return c.URL + "?" + q.Encode()
}

// ValidPage dipakai gerbang tiruan untuk memeriksa tautan di atas.
func (c Config) ValidPage(q url.Values) bool {
	signature := q.Get("signature")
	q.Del("signature")
	return c.valid(q.Encode(), signature)
}

const tolerance = 5 * time.Minute

var ErrSignature = errors.New("tanda tangan webhook tidak sah")

// Sign memasang header menurut spesifikasi Standard Webhooks.
func (c Config) Sign(h http.Header, id string, body []byte, now time.Time) {
	at := strconv.FormatInt(now.Unix(), 10)
	h.Set("webhook-id", id)
	h.Set("webhook-timestamp", at)
	h.Set("webhook-signature", c.sign(id+"."+at+"."+string(body)))
}

// Verify memeriksa bahwa body datang dari gerbang dan belum lama. ID
// dan waktunya ikut ditandatangani, jadi rekaman lama tidak dapat
// diputar ulang dengan waktu baru.
func (c Config) Verify(h http.Header, body []byte, now time.Time) error {
	id, at := h.Get("webhook-id"), h.Get("webhook-timestamp")
	sec, err := strconv.ParseInt(at, 10, 64)
	if err != nil || id == "" ||
		now.Sub(time.Unix(sec, 0)).Abs() > tolerance {
		return ErrSignature
	}
	// Beberapa tanda tangan dipisah spasi selama rahasianya diganti.
	for _, s := range strings.Fields(h.Get("webhook-signature")) {
		if c.valid(id+"."+at+"."+string(body), s) {
			return nil
		}
	}
	return ErrSignature
}
