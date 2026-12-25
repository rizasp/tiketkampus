// Package push menyimpan browser yang meminta pengingat dan mencatat
// pengingat yang sudah waktunya. Yang mengirim: layanan notifikasi.
package push

import (
	"errors"
	"net/url"
	"slices"
	"strings"
)

// Subscription adalah hasil pushManager.subscribe() di browser.
type Subscription struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Lang string `json:"lang"`
}

var ErrInvalid = errors.New("langganan push tidak sah")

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
