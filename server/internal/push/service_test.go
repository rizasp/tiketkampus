package push

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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

// Kunci contoh dari RFC 8291 lampiran A.
const (
	testP256dh = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-" +
		"AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	testAuth = "BTBZMqHH6r4Tts7J_aSIgg"
)

// toService mengalihkan request untuk push service asli ke server test.
type toService struct{ host string }

func (t toService) RoundTrip(r *http.Request) (*http.Response, error) {
	r.URL.Scheme, r.URL.Host = "http", t.host
	return http.DefaultTransport.RoundTrip(r)
}

func TestRemind(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var received atomic.Int64
	var status atomic.Int64
	status.Store(201)
	service := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Konser") {
			t.Error("isi pengingat terkirim tanpa dienkripsi")
		}
		if r.Header.Get("Topic") != "acara-2" ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") {
			t.Errorf("header = %v", r.Header)
		}
		received.Add(1)
		w.WriteHeader(int(status.Load()))
	}))
	defer service.Close()

	private, public, err := GenerateKeys()
	if err != nil {
		t.Fatal(err)
	}
	var starts time.Time
	if err := pool.QueryRow(ctx, `SELECT starts_at FROM events
		WHERE id = 2`).Scan(&starts); err != nil {
		t.Fatal(err)
	}
	now := starts.Add(-25 * time.Hour)
	s := NewService(pool, Config{PublicKey: public, PrivateKey: private,
		Subject: "admin@tiket.kampus.example"}, "https://tiket.example",
		func() time.Time { return now })
	s.client.Transport = toService{service.Listener.Addr().String()}

	// Rina (4) memesan dua kali; pesanan panitia (1) dibatalkan.
	if _, err := pool.Exec(ctx, `INSERT INTO orders (user_id,
		ticket_type_id, quantity, unit_price, status) VALUES
		(4, 3, 1, 75000, 'paid'), (4, 4, 1, 250000, 'paid'),
		(1, 3, 1, 75000, 'cancelled')`); err != nil {
		t.Fatal(err)
	}
	sub := Subscription{Endpoint: "https://fcm.googleapis.com/rina",
		Lang: "id"}
	sub.Keys.P256dh, sub.Keys.Auth = testP256dh, testAuth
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

	// Push service sedang sibuk: kesalahannya sampai ke antrean, yang
	// akan mengantar pesan ini lagi.
	status.Store(http.StatusServiceUnavailable)
	if s.Send(ctx, due) == nil {
		t.Error("kegagalan sementara disembunyikan")
	}
	status.Store(http.StatusCreated)
	if err := s.Send(ctx, due); err != nil || received.Load() != 2 {
		t.Errorf("percobaan kedua: %v, diterima %d", err, received.Load())
	}

	// Izin dicabut: push service menjawab 410, langganan dihapus.
	status.Store(http.StatusGone)
	if err := s.Send(ctx, due); err != nil {
		t.Error(err)
	}
	var left int
	err = pool.QueryRow(ctx, `SELECT count(*) FROM push_subscriptions
		WHERE user_id = 4`).Scan(&left)
	if left != 0 || err != nil {
		t.Errorf("langganan tersisa %d, %v", left, err)
	}
	if err := s.Send(ctx, due); err != nil || received.Load() != 3 {
		t.Errorf("tanpa langganan: %v, diterima %d", err, received.Load())
	}
}

func TestMessage(t *testing.T) {
	starts := time.Date(2027, 1, 20, 19, 0, 0, 0, wib)
	r := reminder{EventID: 2, Title: "Konser", Venue: "Aula",
		StartsAt: starts}
	s := &Service{baseURL: "https://tiket.example"}
	for _, tc := range []struct {
		lang   string
		before time.Duration
		want   string
	}{
		{"id", 23 * time.Hour, "Besok pukul 19.00 WIB di Aula."},
		{"id", 2 * time.Hour, "Hari ini pukul 19.00 WIB di Aula."},
		{"en", 23 * time.Hour, "Tomorrow at 19:00 WIB, Aula."},
	} {
		s.now = func() time.Time { return starts.Add(-tc.before) }
		r.Sub.Lang = tc.lang
		n := s.message(r)["notification"].(map[string]any)
		if n["body"] != tc.want {
			t.Errorf("%s %v: %q", tc.lang, tc.before, n["body"])
		}
	}
}
