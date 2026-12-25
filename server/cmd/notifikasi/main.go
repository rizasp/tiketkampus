// notifikasi mengirim email dan pengingat push. Hanya layanan ini yang
// memegang kata sandi SMTP dan kunci VAPID. Ia tidak menyimpan data
// acara, pesanan, atau pengguna: isi setiap surat ditanyakan kepada
// aplikasi utama tepat sebelum dikirim.
//
//	notifikasi          bekerja sampai dihentikan
//	notifikasi vapid    membuat pasangan kunci push untuk .env
package main

import (
	"context"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	webpush "github.com/SherClockHolmes/webpush-go"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/jobs"
	"tiketkampus/internal/outbound"
	"tiketkampus/internal/service"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	if err := run(); err != nil {
		slog.Error("notifikasi berhenti dengan kesalahan", "err", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) > 1 && os.Args[1] == "vapid" {
		private, public, err := webpush.GenerateVAPIDKeys()
		if err == nil {
			fmt.Printf("TIKET_VAPID_PUBLIC_KEY=%s\nNOTIF_VAPID_PUBLIC_KEY"+
				"=%[1]s\nNOTIF_VAPID_PRIVATE_KEY=%s\n", public, private)
		}
		return err
	}
	env := &service.Env{Prefix: "NOTIF_"}
	m := Mailer{Addr: env.Must("SMTP_ADDR"), User: env.Get("SMTP_USER"),
		Password: env.Get("SMTP_PASSWORD"), From: env.Must("MAIL_FROM")}
	n := &notifier{domain: m.Domain(), send: m.Send, now: time.Now,
		app: service.Client{Base: env.Must("APP_URL"),
			Token: env.Secret("APP_TOKEN")},
		vapid: vapid{Public: env.Get("VAPID_PUBLIC_KEY"),
			Private: env.Get("VAPID_PRIVATE_KEY"),
			Subject: env.Get("VAPID_SUBJECT")},
		client: outbound.NewClient(10 * time.Second)}
	amqp := env.Must("AMQP_URL")
	return service.Run("notifikasi", env, migrations, func(
		ctx context.Context, b service.Base) error {
		n.db = b.DB
		var wg sync.WaitGroup
		defer wg.Wait()
		wg.Go(func() {
			jobs.Every(ctx, time.Hour, b.Log, "catatan email dihapus",
				n.expire)
		})
		jobs.Runner{DB: b.DB, AMQPURL: amqp, Log: b.Log,
			Consumers: n.consumers()}.Run(ctx)
		return nil
	})
}

// consumers memakai nama antrean yang sama dengan ketika pekerjaan ini
// masih di worker aplikasi utama. Selama pergantian, yang lama dan yang
// baru berbagi satu antrean: tidak ada pesan yang dikerjakan dua kali.
func (n *notifier) consumers() []jobs.Consumer {
	list := []jobs.Consumer{
		{Queue: broker.Queue{Name: "etiket", Keys: []string{"order.paid"},
			Retries: 8, Delay: 30 * time.Second}, Workers: 4,
			Handle: jobs.Handler(n.eticket)},
		{Queue: broker.Queue{Name: "kabar",
			Keys: []string{"newsletter.due"}, Retries: 8,
			Delay: time.Minute}, Workers: 2,
			Handle: jobs.Handler(n.newsletter)},
	}
	if n.vapid.Private != "" {
		list = append(list, jobs.Consumer{Queue: broker.Queue{
			Name: "pengingat", Keys: []string{"reminder.due"}, Retries: 5,
			Delay: time.Minute}, Workers: 4,
			Handle: jobs.Handler(n.reminder)})
	}
	return list
}
