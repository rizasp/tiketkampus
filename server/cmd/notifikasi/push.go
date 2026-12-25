package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"

	"tiketkampus/internal/outbox"
)

type vapid struct{ Public, Private, Subject string }

// endpoint menunjuk satu browser. Ia dipakai di dua pesan: reminder.due
// yang datang dan subscription.gone yang pergi.
type endpoint struct {
	EventID  int    `json:"event_id,omitempty"`
	Endpoint string `json:"endpoint"`
}

var errGone = errors.New("langganan sudah tidak berlaku")

// reminder mengirim satu pengingat. Bila pesannya diantar dua kali,
// Topic dan tag membuat pengingat kedua menggantikan yang pertama.
func (n *notifier) reminder(ctx context.Context, d endpoint) error {
	r, ok, err := ask[reminder](ctx, n, fmt.Sprintf(
		"/v1/reminders/%d?endpoint=%s", d.EventID,
		url.QueryEscape(d.Endpoint)))
	if err != nil || !ok {
		return err
	}
	err = n.push(ctx, r)
	if !errors.Is(err, errGone) {
		return err
	}
	// Izinnya dicabut di browser. Tabel langganan bukan milik kita, jadi
	// pemiliknya kita kabari.
	return pgx.BeginFunc(ctx, n.db, func(tx pgx.Tx) error {
		return outbox.Add(ctx, tx, "subscription.gone",
			endpoint{Endpoint: d.Endpoint})
	})
}

// push menyerahkan satu pesan terenkripsi kepada push service.
func (n *notifier) push(ctx context.Context, r reminder) error {
	data, err := json.Marshal(n.message(r))
	if err != nil {
		return err
	}
	res, err := webpush.SendNotificationWithContext(ctx, data,
		&webpush.Subscription{Endpoint: r.Endpoint, Keys: webpush.Keys{
			P256dh: r.P256dh, Auth: r.Auth}},
		&webpush.Options{
			Subscriber:      n.vapid.Subject,
			VAPIDPublicKey:  n.vapid.Public,
			VAPIDPrivateKey: n.vapid.Private,
			TTL:             int(r.StartsAt.Sub(n.now()).Seconds()),
			Topic:           fmt.Sprintf("acara-%d", r.EventID),
			HTTPClient:      n.client,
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

// Isi pengingat: acaranya besok atau hari ini, menurut WIB.
var texts = map[string]struct{ tomorrow, today, clock string }{
	"id": {"Besok pukul %s WIB di %s.", "Hari ini pukul %s WIB di %s.",
		"15.04"},
	"en": {"Tomorrow at %s WIB, %s.", "Today at %s WIB, %s.", "15:04"},
}

// message memakai format Declarative Web Push; browser yang belum
// mengenalnya menyerahkan JSON yang sama kepada service worker.
// Notifikasi tampil di layar terkunci: kode tiket tidak disertakan.
func (n *notifier) message(r reminder) map[string]any {
	starts, text := r.StartsAt.In(wib), texts[r.Lang]
	format := text.tomorrow
	if starts.YearDay() == n.now().In(wib).YearDay() {
		format = text.today
	}
	return map[string]any{
		"web_push": 8030,
		"notification": map[string]any{
			"title": r.Event,
			"body": fmt.Sprintf(format, starts.Format(text.clock),
				r.Venue),
			"lang":     r.Lang,
			"tag":      fmt.Sprintf("acara-%d", r.EventID),
			"navigate": r.URL,
		},
	}
}
