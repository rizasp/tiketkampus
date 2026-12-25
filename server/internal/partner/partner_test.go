package partner

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/order"
	"tiketkampus/internal/pass"
	"tiketkampus/internal/privacy"
	"tiketkampus/internal/push"
	"tiketkampus/kontrak"
)

// TestContract memeriksa sisi aplikasi utama dari setiap kontrak.
func TestContract(t *testing.T) {
	kontrak.Reads[order.Payment](t, "payment.received")
	kontrak.Sends[order.Decided](t, "payment.decided")
	kontrak.Sends[order.Paid](t, "order.paid")
	kontrak.Sends[push.Due](t, "reminder.due")
	kontrak.Reads[push.Gone](t, "subscription.gone")
	kontrak.Sends[privacy.NewsletterDue](t, "newsletter.due")
	kontrak.Sends[charge](t, "charge")
	kontrak.Reads[page](t, "charge.reply")
	kontrak.Sends[Eticket](t, "eticket")
	kontrak.Sends[Reminder](t, "reminder")
	kontrak.Sends[Newsletter](t, "newsletter")
}

const token = "token-notifikasi-pengujian"

func TestContent(t *testing.T) {
	pool := dbtest.New(t)
	ctx := t.Context()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	const browser = "https://fcm.googleapis.com/a?b=c&d"
	var granted, withdrawn string
	err := pool.QueryRow(ctx, `INSERT INTO consents (user_id, purpose,
		notice) VALUES (4, 'newsletter', 'x') RETURNING id::text`).
		Scan(&granted)
	if err != nil {
		t.Fatal(err)
	}
	err = pool.QueryRow(ctx, `INSERT INTO consents (user_id, purpose,
		notice, withdrawn_at) VALUES (1, 'newsletter', 'x', now())
		RETURNING id::text`).Scan(&withdrawn)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`INSERT INTO orders (user_id,
			ticket_type_id, quantity, unit_price, status) VALUES
			(4, 3, 2, 75000, 'paid'), (4, 3, 1, 75000, 'pending')`,
		`INSERT INTO tickets (order_id, code) VALUES
			(1, 'TK-AAAAAAAAAAAA'), (1, 'TK-BBBBBBBBBBBB')`,
		`INSERT INTO push_subscriptions (endpoint, user_id, p256dh, auth,
			lang) VALUES ('` + browser + `', 4, 'p', 'a', 'en')`} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	key, err := pass.NewSigner(base64.StdEncoding.EncodeToString(
		make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	h := Handler(pool, token, "https://tk.example", key,
		slog.New(slog.DiscardHandler))
	get := func(path, token string, out any) int {
		t.Helper()
		r := httptest.NewRequest("GET", path, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code
	}
	var e Eticket
	if get("/v1/etickets/1", token, &e) != 200 || len(e.Codes) != 2 ||
		e.Email != "rina@mhs.example" ||
		e.URL != "https://tk.example/app/tickets" {
		t.Errorf("e-tiket = %+v", e)
	}
	signed, err := pass.Open(e.Passes[1], key.Public())
	if err != nil || signed != (pass.Ticket{EventID: 2, TypeID: 3,
		Code: "TK-BBBBBBBBBBBB"}) {
		t.Errorf("isi QR = %+v, %v", signed, err)
	}
	var r Reminder
	if get("/v1/reminders/2?endpoint="+url.QueryEscape(browser), token,
		&r) != 200 || r.Endpoint != browser || r.Lang != "en" {
		t.Errorf("pengingat = %+v", r)
	}
	var n Newsletter
	if get("/v1/newsletters/"+granted, token, &n) != 200 ||
		n.Unsubscribe != "https://tk.example/berhenti/"+granted {
		t.Errorf("kabar = %+v", n)
	}
	for path, token := range map[string]string{
		"/v1/etickets/2":                token, // belum lunas
		"/v1/etickets/99":               token,
		"/v1/etickets/x":                token,
		"/v1/reminders/2?endpoint=lain": token,
		"/v1/newsletters/" + withdrawn:  token,
		"/v1/newsletters/x":             token,
	} {
		if code := get(path, token, nil); code != 404 {
			t.Errorf("%s: %d", path, code)
		}
	}
	for _, wrong := range []string{"", "tebakan", token + "x"} {
		if code := get("/v1/etickets/1", wrong, nil); code != 401 {
			t.Errorf("token %q: %d", wrong, code)
		}
	}
}
