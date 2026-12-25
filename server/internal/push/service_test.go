package push

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
)

func TestAllowed(t *testing.T) {
	for endpoint, want := range map[string]bool{
		"https://fcm.googleapis.com/fcm/send/x":             true,
		"https://updates.push.services.mozilla.com/wpush/x": true,
		"https://web.push.apple.com/x":                      true,
		"http://fcm.googleapis.com/x":                       false,
		"https://fcm.googleapis.com.jahat.example/x":        false,
		"https://notpush.apple.com/x":                       false,
		"https://fcm.googleapis.com:5432/x":                 false,
		"https://169.254.169.254/latest/meta-data":          false,
	} {
		if got := allowed(endpoint); got != want {
			t.Errorf("%s: %v", endpoint, got)
		}
	}
}

func TestRemind(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var starts time.Time
	if err := pool.QueryRow(ctx, `SELECT starts_at FROM events
		WHERE id = 2`).Scan(&starts); err != nil {
		t.Fatal(err)
	}
	now := starts.Add(-25 * time.Hour)
	s := NewService(pool, "kunci-publik",
		func() time.Time { return now })

	// Rina (4) memesan dua kali; pesanan panitia (1) dibatalkan.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (user_id,
		ticket_type_id, quantity, unit_price, status) VALUES
		(4, 3, 1, 75000, 'paid'), (4, 4, 1, 250000, 'paid'),
		(1, 3, 1, 75000, 'cancelled')`); err != nil {
		t.Fatal(err)
	}
	sub := Subscription{Endpoint: "https://fcm.googleapis.com/rina",
		Lang: "id"}
	sub.Keys.P256dh, sub.Keys.Auth = "kunci", "auth"
	other := sub
	other.Endpoint = "https://fcm.googleapis.com/panitia"
	if err := s.Subscribe(ctx, 4, sub); err != nil {
		t.Fatal(err)
	}
	if err := s.Subscribe(ctx, 1, other); err != nil {
		t.Fatal(err)
	}

	expect := func(when string, want int) {
		t.Helper()
		if n, err := s.Remind(ctx); n != want || err != nil {
			t.Errorf("%s: %d dicatat, %v", when, n, err)
		}
	}
	expect("25 jam sebelumnya", 0)
	now = starts.Add(-23 * time.Hour)
	expect("23 jam sebelumnya", 1)
	expect("semenit kemudian", 0)
	var body []byte
	if err := pool.QueryRow(ctx, `SELECT body FROM outbox
		WHERE key = 'reminder.due'`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	var due Due
	if err := json.Unmarshal(body, &due); err != nil {
		t.Fatal(err)
	}

	// Layanan notifikasi mengabarkan bahwa izinnya sudah dicabut.
	if err := Forget(ctx, pool, Gone{due.Endpoint}); err != nil {
		t.Fatal(err)
	}
	var left int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions
		WHERE user_id = 4`).Scan(&left)
	if left != 0 || err != nil {
		t.Errorf("langganan tersisa %d, %v", left, err)
	}
}
