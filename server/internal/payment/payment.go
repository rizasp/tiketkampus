// Package payment adalah bahasa gerbang pembayaran: tautan menuju
// halaman bayar, webhook, dan pengembalian uang. Sejak Bab 24 hanya
// layanan pembayaran dan gerbang tiruan yang memakainya.
package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	URL    string // alamat gerbang, mis. https://bayar.example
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
	return c.URL + "/bayar?" + q.Encode()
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

// Refund meminta gerbang mengembalikan seluruh uang satu pembayaran. Id
// yang sama boleh dikirim berulang: gerbang mengembalikannya sekali.
func (c Config) Refund(ctx context.Context, id string,
	amount int) error {
	body, err := json.Marshal(map[string]any{"payment_id": id,
		"amount": amount})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.URL+"/refunds",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	c.Sign(req.Header, "refund_"+id, body, time.Now())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("gerbang menjawab %s", res.Status)
	}
	return nil
}
