package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/service"
	"tiketkampus/kontrak"
)

func TestContract(t *testing.T) {
	kontrak.Reads[orderPaid](t, "order.paid")
	kontrak.Reads[newsletterDue](t, "newsletter.due")
	kontrak.Reads[endpoint](t, "reminder.due")
	kontrak.Sends[endpoint](t, "subscription.gone")
	kontrak.Reads[ticket](t, "eticket")
	kontrak.Reads[reminder](t, "reminder")
	kontrak.Reads[newsletter](t, "newsletter")
}

// newTest menyiapkan layanan ini dengan aplikasi utama tiruan. Jawaban
// tiruannya contoh dari kontrak, bukan karangan kita.
func newTest(t *testing.T) (n *notifier, app *fakeApp) {
	app = &fakeApp{t: t}
	server := httptest.NewServer(app)
	t.Cleanup(server.Close)
	return &notifier{db: dbtest.NewFrom(t, migrations),
		app:    service.Client{Base: server.URL, Token: "t"},
		domain: "tiket.example", now: time.Now}, app
}

type fakeApp struct {
	t      *testing.T
	status int
	asked  []string
}

func (a *fakeApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.asked = append(a.asked, r.RequestURI)
	if a.status != 0 {
		w.WriteHeader(a.status)
		return
	}
	var v any
	switch strings.Split(r.URL.Path, "/")[2] {
	case "etickets":
		v = kontrak.Reads[ticket](a.t, "eticket")
	case "reminders":
		v = kontrak.Reads[reminder](a.t, "reminder")
	case "newsletters":
		v = kontrak.Reads[newsletter](a.t, "newsletter")
	}
	json.NewEncoder(w).Encode(v)
}

func TestEticket(t *testing.T) {
	n, app := newTest(t)
	ctx := t.Context()
	var mails []Mail
	down := errors.New("server surat mati")
	fail := down
	n.send = func(_ context.Context, m Mail) error {
		mails = append(mails, m)
		return fail
	}
	paid := orderPaid{7}
	if err := n.eticket(ctx, paid); !errors.Is(err, down) {
		t.Fatalf("kesalahan disembunyikan: %v", err)
	}
	fail = nil
	for range 3 { // pesan yang sama diantar tiga kali
		if err := n.eticket(ctx, paid); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 2 || mails[0].ID != mails[1].ID ||
		len(app.asked) != 2 {
		t.Errorf("%d email, seharusnya satu gagal dan satu berhasil",
			len(mails))
	}
	m := mails[0]
	if m.To != "rina@mhs.example" || !bytes.HasPrefix(m.PDF,
		[]byte("%PDF-")) || bytes.Count(m.PDF, []byte("/Type /Page\n")) != 2 {
		t.Errorf("email = %+v", m)
	}
	// Dibatalkan sebelum giliran kita: selesai, tanpa email. Aplikasi
	// utama sedang mati: coba lagi nanti.
	for status, retry := range map[int]bool{404: false, 503: true} {
		app.status = status
		err := n.eticket(ctx, orderPaid{8})
		if (err != nil) != retry || len(mails) != 2 {
			t.Errorf("%d: %v, %d email", status, err, len(mails))
		}
	}
}

func TestNewsletter(t *testing.T) {
	n, app := newTest(t)
	var mails []Mail
	n.send = func(_ context.Context, m Mail) error {
		mails = append(mails, m)
		return nil
	}
	due := newsletterDue{ConsentID: "a", Issue: "kabar-2027-03"}
	for range 2 {
		if err := n.newsletter(t.Context(), due); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 1 || !strings.Contains(mails[0].Text,
		mails[0].Unsubscribe) {
		t.Errorf("%+v", mails)
	}
	app.status, due.ConsentID = 404, "b" // ditarik sesudah dititipkan
	err := n.newsletter(t.Context(), due)
	if err != nil || len(mails) != 1 {
		t.Errorf("%v, %d email", err, len(mails))
	}
}

// toService mengalihkan request untuk push service asli ke server test.
type toService struct{ host string }

func (t toService) RoundTrip(r *http.Request) (*http.Response, error) {
	r.URL.Scheme, r.URL.Host = "http", t.host
	return http.DefaultTransport.RoundTrip(r)
}

func TestReminder(t *testing.T) {
	n, app := newTest(t)
	ctx := t.Context()
	status, received := http.StatusServiceUnavailable, 0
	browser := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "Konser") {
			t.Error("isi pengingat terkirim tanpa dienkripsi")
		}
		if r.Header.Get("Topic") != "acara-2" ||
			!strings.HasPrefix(r.Header.Get("Authorization"), "vapid ") {
			t.Errorf("header = %v", r.Header)
		}
		received++
		w.WriteHeader(status)
	}))
	defer browser.Close()
	n.client = &http.Client{
		Transport: toService{browser.Listener.Addr().String()}}
	var err error
	n.vapid.Private, n.vapid.Public, err = webpush.GenerateVAPIDKeys()
	if err != nil {
		t.Fatal(err)
	}
	n.now = func() time.Time {
		return time.Date(2027, 1, 19, 12, 0, 0, 0, time.UTC)
	}
	due := endpoint{2, "https://fcm.googleapis.com/x"}

	// Push service sedang sibuk: kesalahannya sampai ke antrean, yang
	// akan mengantar pesan ini lagi.
	if n.reminder(ctx, due) == nil {
		t.Error("kegagalan sementara disembunyikan")
	}
	for _, status = range []int{http.StatusCreated, http.StatusGone} {
		if err := n.reminder(ctx, due); err != nil {
			t.Error(err)
		}
	}
	// Izin dicabut: pemilik tabel langganan dikabari.
	var body string
	err = n.db.QueryRow(ctx, `SELECT body->>'endpoint' FROM outbox
		WHERE key = 'subscription.gone'`).Scan(&body)
	if err != nil || body != due.Endpoint || received != 3 {
		t.Errorf("%q, %v, %d kiriman", body, err, received)
	}
	app.status = http.StatusNotFound // acaranya sudah mulai
	if err := n.reminder(ctx, due); err != nil || received != 3 {
		t.Errorf("%v, %d kiriman", err, received)
	}
}

func TestMessage(t *testing.T) {
	starts := time.Date(2027, 1, 20, 19, 0, 0, 0, wib)
	r := reminder{EventID: 2, Event: "Konser", Venue: "Aula",
		StartsAt: starts}
	n := &notifier{}
	for _, tc := range []struct {
		lang   string
		before time.Duration
		want   string
	}{
		{"id", 23 * time.Hour, "Besok pukul 19.00 WIB di Aula."},
		{"id", 2 * time.Hour, "Hari ini pukul 19.00 WIB di Aula."},
		{"en", 23 * time.Hour, "Tomorrow at 19:00 WIB, Aula."},
	} {
		n.now = func() time.Time { return starts.Add(-tc.before) }
		r.Lang = tc.lang
		got := n.message(r)["notification"].(map[string]any)
		if got["body"] != tc.want {
			t.Errorf("%s %v: %q", tc.lang, tc.before, got["body"])
		}
	}
}

// smtp menjawab setiap perintah; RCPT TO dijawab dengan reply.
func smtp(t *testing.T, reply string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fmt.Fprint(c, "220 siap\r\n")
				r := bufio.NewScanner(c)
				for r.Scan() {
					answer := "250 ok"
					if strings.HasPrefix(r.Text(), "RCPT") {
						answer = reply
					}
					io.WriteString(c, answer+"\r\n")
				}
			}()
		}
	}()
	return l.Addr().String()
}

func TestSendErrors(t *testing.T) {
	for reply, permanent := range map[string]bool{
		"550 5.1.1 alamat tidak dikenal": true,
		"451 4.7.1 coba lagi nanti":      false,
	} {
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		m := Mailer{Addr: smtp(t, reply), From: "tiket@kampus.example"}
		err := m.Send(ctx, Mail{ID: "a@b", Name: "Rina",
			To: "rina@mhs.example", Subject: "s", Text: "t", File: "f.pdf"})
		stop()
		if err == nil || errors.Is(err, broker.ErrPermanent) != permanent {
			t.Errorf("%s: %v", reply, err)
		}
	}
}
