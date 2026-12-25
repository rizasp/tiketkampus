// panggung menyalakan seluruh TiketKampus untuk test end-to-end:
// PostgreSQL, RabbitMQ, S3, dan server surat di container, lalu ketiga
// layanan dan gerbang pembayaran tiruan sebagai proses biasa. Semuanya
// kosong setiap kali dinyalakan, dan hilang setelah dimatikan.
//
//	go run ./cmd/panggung     # dari server/, sesudah npm run build
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	webpush "github.com/SherClockHolmes/webpush-go"
	"github.com/jackc/pgx/v5"
	"github.com/testcontainers/testcontainers-go/wait"

	"tiketkampus/internal/testenv"
)

const base = "http://localhost:8180"

var mail = testenv.Service{Name: "surat", Image: "axllent/mailpit:v1.35",
	Port:  "1025/tcp",
	Ready: wait.ForListeningPort("1025/tcp"),
	URL:   func(at string) string { return at }}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	if _, err := os.Stat("../web-react/dist/index.html"); err != nil {
		return errors.New("jalankan npm run build di web-react/ dulu")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	database, err1 := testenv.Postgres.Run(ctx)
	queue, err2 := testenv.RabbitMQ.Run(ctx)
	files, err3 := testenv.S3.Run(ctx)
	smtp, err4 := mail.Run(ctx)
	private, public, err5 := webpush.GenerateVAPIDKeys()
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		return err
	}
	bayar, err1 := own(ctx, database, "bayar")
	notif, err2 := own(ctx, database, "notif")
	if err := errors.Join(err1, err2); err != nil {
		return err
	}
	for k, v := range map[string]string{
		"TIKET_ADDR": "127.0.0.1:8180", "TIKET_BASE_URL": base,
		"TIKET_WEB_DIR":          "../web-react/dist",
		"TIKET_RATE_LIMIT":       "20", // semua test dari satu alamat
		"TIKET_DATABASE_URL":     database,
		"TIKET_AMQP_URL":         queue,
		"TIKET_VAPID_PUBLIC_KEY": public,
		// Kunci contoh; test menandatangani tiketnya sendiri dengannya.
		"TIKET_PASS_KEY":        "cGFuZ2d1bmctaGFueWEtdW50dWstcGVuZ3VqaWFuLTE=",
		"TIKET_PAYMENT_SERVICE": "http://127.0.0.1:8192",
		"TIKET_PAYMENT_TOKEN":   "token-pembayaran-panggung",
		"TIKET_PARTNER_ADDR":    "127.0.0.1:8181",
		"TIKET_PARTNER_TOKEN":   "token-notifikasi-panggung",

		"TIKET_S3_ENDPOINT": files, "TIKET_S3_BUCKET": "tes",
		"TIKET_S3_ACCESS_KEY": "tes",
		"TIKET_S3_SECRET_KEY": "rahasia-tes",

		"BAYAR_ADDR": "127.0.0.1:8191", "BAYAR_DATABASE_URL": bayar,
		"BAYAR_PARTNER_ADDR": "127.0.0.1:8192", "BAYAR_AMQP_URL": queue,
		"BAYAR_TOKEN":       "token-pembayaran-panggung",
		"BAYAR_GATE_URL":    "http://localhost:8190",
		"BAYAR_GATE_SECRET": "rahasia-panggung-pengujian",

		"NOTIF_DATABASE_URL": notif, "NOTIF_AMQP_URL": queue,
		"NOTIF_APP_URL":           "http://127.0.0.1:8181",
		"NOTIF_APP_TOKEN":         "token-notifikasi-panggung",
		"NOTIF_SMTP_ADDR":         smtp,
		"NOTIF_MAIL_FROM":         "tiket@kampus.example",
		"NOTIF_VAPID_PUBLIC_KEY":  public,
		"NOTIF_VAPID_PRIVATE_KEY": private,
		"NOTIF_VAPID_SUBJECT":     "mailto:panitia@hmif.example",
	} {
		os.Setenv(k, v)
	}

	bin, err := os.MkdirTemp("", "panggung")
	if err != nil {
		return err
	}
	defer os.RemoveAll(bin)
	start := func(name string, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, name, args...)
		c.Cancel = func() error { return c.Process.Signal(os.Interrupt) }
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		return c
	}
	err = start("go", "build", "-o", bin, "./cmd/tiketkampus",
		"./cmd/pembayaran", "./cmd/notifikasi", "./cmd/gerbang").Run()
	if err != nil {
		return err
	}
	app := filepath.Join(bin, "tiketkampus")
	if err := start(app, "seed").Run(); err != nil {
		return err
	}
	// Test menyiapkan acaranya sendiri lewat basis data ini.
	where, _ := json.Marshal(map[string]string{"database": database})
	if err := os.WriteFile("../e2e/.panggung.json", where,
		0o600); err != nil {
		return err
	}

	program := func(name string, args ...string) *exec.Cmd {
		return start(filepath.Join(bin, name), args...)
	}
	all := []*exec.Cmd{program("tiketkampus", "serve"),
		program("tiketkampus", "worker"),
		program("pembayaran"), program("notifikasi"),
		program("gerbang", "-addr", "127.0.0.1:8190", "-webhook",
			"http://127.0.0.1:8191/api/v1/payments/webhook")}
	done := make(chan error, len(all))
	for _, c := range all {
		go func() { done <- c.Run() }()
	}
	err = <-done // satu berhenti, semuanya dihentikan
	cancel()
	for range all[1:] {
		<-done
	}
	return errors.Join(errors.New("satu proses berhenti"), err)
}

// own membuat basis data untuk satu layanan dan memberi alamatnya.
func own(ctx context.Context, database, name string) (string, error) {
	c, err := pgx.Connect(ctx, database)
	if err != nil {
		return "", err
	}
	defer c.Close(ctx)
	_, err = c.Exec(ctx, "CREATE DATABASE "+name)
	u, _ := url.Parse(database)
	u.Path = "/" + name
	return u.String(), err
}
