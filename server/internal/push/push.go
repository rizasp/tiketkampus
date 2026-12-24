// Package push mengirim pengingat acara lewat Web Push.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"slices"
	"strings"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// Config adalah pasangan kunci VAPID (RFC 8292) dan alamat yang dapat
// dihubungi pengelola push service. PublicKey kosong = push dimatikan.
type Config struct {
	PublicKey  string
	PrivateKey string
	Subject    string // email atau URL https
}

// GenerateKeys membuat pasangan kunci baru. Cukup sekali: kunci yang
// diganti membuat semua langganan lama tidak berlaku.
func GenerateKeys() (private, public string, err error) {
	return webpush.GenerateVAPIDKeys()
}

// Subscription adalah hasil pushManager.subscribe() di browser.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Lang string `json:"lang"`
}

var (
	ErrInvalid = errors.New("langganan push tidak sah")
	errGone    = errors.New("langganan sudah tidak berlaku")
)

// allowedHosts adalah push service milik Chrome dan Edge baru, Firefox,
// Safari, dan Edge di Windows.
var allowedHosts = []string{"fcm.googleapis.com",
	"push.services.mozilla.com", "push.apple.com", "notify.windows.com"}

// allowed menolak alamat lain. Tanpa ini siapa pun dapat menyuruh
// server mengirim request ke alamat internal (SSRF).
func allowed(endpoint string) bool {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Port() != "" {
		return false
	}
	return slices.ContainsFunc(allowedHosts, func(host string) bool {
		return u.Hostname() == host ||
			strings.HasSuffix(u.Hostname(), "."+host)
	})
}

// send menyerahkan satu pesan terenkripsi kepada push service.
func (s *Service) send(ctx context.Context, sub Subscription, topic string,
	ttl time.Duration, message any) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	res, err := webpush.SendNotificationWithContext(ctx, data,
		&webpush.Subscription{Endpoint: sub.Endpoint, Keys: webpush.Keys{
			P256dh: sub.Keys.P256dh, Auth: sub.Keys.Auth}},
		&webpush.Options{
			Subscriber:      s.cfg.Subject,
			VAPIDPublicKey:  s.cfg.PublicKey,
			VAPIDPrivateKey: s.cfg.PrivateKey,
			TTL:             int(ttl.Seconds()),
			Topic:           topic,
			HTTPClient:      s.client,
		})
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == 404 || res.StatusCode == 410:
		return errGone
	case res.StatusCode >= 300:
		body, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		return fmt.Errorf("push service: %s: %s", res.Status, body)
	}
	return nil
}
