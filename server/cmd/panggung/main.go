// panggung menyalakan seluruh TiketKampus untuk test end-to-end:
// PostgreSQL, RabbitMQ, S3, dan server surat di container, lalu server,
// worker, dan gerbang pembayaran tiruan sebagai proses biasa. Semuanya
// kosong setiap kali dinyalakan, dan hilang setelah dimatikan.
//
//	go run ./cmd/panggung     # dari server/, sesudah npm run build
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/testcontainers/testcontainers-go/wait"

	"tiketkampus/internal/push"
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
	private, public, err5 := push.GenerateKeys()
	if err := errors.Join(err1, err2, err3, err4, err5); err != nil {
		return err
	}
	for k, v := range map[string]string{
		"TIKET_ADDR": "127.0.0.1:8180", "TIKET_BASE_URL": base,
		"TIKET_WEB_DIR":        "../web-react/dist",
		"TIKET_RATE_LIMIT":     "20", // semua test dari satu alamat
		"TIKET_DATABASE_URL":   database,
		"TIKET_AMQP_URL":       queue,
		"TIKET_SMTP_ADDR":      smtp,
		"TIKET_MAIL_FROM":      "tiket@kampus.example",
		"TIKET_PAYMENT_URL":    "http://localhost:8190/bayar",
		"TIKET_PAYMENT_SECRET": "rahasia-panggung-pengujian",

		"TIKET_S3_ENDPOINT": files, "TIKET_S3_BUCKET": "tes",
		"TIKET_S3_ACCESS_KEY":     "tes",
		"TIKET_S3_SECRET_KEY":     "rahasia-tes",
		"TIKET_VAPID_PUBLIC_KEY":  public,
		"TIKET_VAPID_PRIVATE_KEY": private,
		"TIKET_VAPID_SUBJECT":     "mailto:panitia@hmif.example",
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
		"./cmd/gerbang").Run()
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

	done := make(chan error, 3)
	for _, c := range []*exec.Cmd{start(app, "worker"),
		start(filepath.Join(bin, "gerbang"), "-addr", "127.0.0.1:8190",
			"-webhook", base+"/api/v1/payments/webhook"),
		start(app, "serve")} {
		go func() { done <- c.Run() }()
	}
	err = <-done // satu berhenti, semuanya dihentikan
	cancel()
	<-done
	<-done
	return errors.Join(errors.New("satu proses berhenti"), err)
}
