package web

import (
	"context"
	"strings"
	"testing"

	"tiketkampus/internal/push"
)

type fakePush struct{}

func (fakePush) PublicKey() string { return "BPublik" }

func (fakePush) Subscribe(_ context.Context, userID int,
	s push.Subscription) error {
	if userID != 4 || !strings.HasPrefix(s.Endpoint, "https://fcm.") {
		return push.ErrInvalid
	}
	return nil
}

func (fakePush) Unsubscribe(context.Context, int, string) error {
	return nil
}

func TestAPIPush(t *testing.T) {
	h := newTestApp(t)
	const path = "/api/v1/push/subscriptions"
	body := func(host string) string {
		return `{"endpoint":"https://` + host + `/x","keys":{"p256dh":"p",` +
			`"auth":"a"},"lang":"id"}`
	}
	if rec := do(h, "POST", path, body("fcm.googleapis.com"),
		nil); rec.Code != 401 {
		t.Errorf("tanpa login: %d", rec.Code)
	}
	rina := login(t, h, "rina@mhs.example")
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"GET", "/api/v1/push/key", "", 200},
		{"POST", path, body("fcm.googleapis.com"), 204},
		{"POST", path, body("jahat.example"), 422},
		{"DELETE", path + "?endpoint=https%3A%2F%2Fx", "", 204},
		{"DELETE", path, "", 400},
	} {
		rec := do(h, tc.method, tc.path, tc.body, rina)
		if rec.Code != tc.want {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}
