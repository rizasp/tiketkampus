// TiketKampus — langkah 21 (Bab 26): pintu masuk tanpa sinyal.
//
//	tiketkampus           menjalankan migrasi lalu server
//	tiketkampus worker    mengerjakan antrean: pembayaran, war tiket, dll.
//	tiketkampus mati <antrean> [ulangi]
//	                      melihat atau mengantar lagi pesan yang gagal
//	tiketkampus sehat     bertanya kepada server yang sedang berjalan
//	tiketkampus migrate   hanya menjalankan migrasi
//	tiketkampus seed      migrasi, lalu isi data contoh (bukan produksi)
//	tiketkampus indeks    menghitung ulang indeks pencarian asisten
//	tiketkampus evaluasi  menguji asisten dengan soal di internal/assistant
//	tiketkampus kabar     mengirim kabar acara kepada yang menyetujuinya
//	tiketkampus laporan   kunjungan dan penjualan tujuh hari terakhir
//	tiketkampus hapuslagi mengulang penghapusan sesudah pemulihan cadangan
//	tiketkampus kunci     membuat kunci penanda tangan e-tiket
//	tiketkampus inventaris
//	                      mencetak rekam kegiatan pemrosesan
//
// Dua layanan lain mempunyai programnya sendiri: cmd/pembayaran dan
// cmd/notifikasi.
package main

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/cache"
	"tiketkampus/internal/config"
	"tiketkampus/internal/dashboard"
	"tiketkampus/internal/db"
	"tiketkampus/internal/debug"
	"tiketkampus/internal/event"
	"tiketkampus/internal/gate"
	"tiketkampus/internal/graph"
	"tiketkampus/internal/jobs"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/order"
	"tiketkampus/internal/partner"
	"tiketkampus/internal/privacy"
	"tiketkampus/internal/push"
	"tiketkampus/internal/service"
	"tiketkampus/internal/stock"
	"tiketkampus/internal/storage"
	"tiketkampus/internal/visits"
	"tiketkampus/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server berhenti dengan kesalahan", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// Periksa perintah lebih dulu: salah ketik gagal seketika, sebelum
	// konfigurasi dibaca dan basis data dibuka.
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve", "worker", "mati", "migrate", "seed", "indeks", "evaluasi",
		"kabar", "laporan", "hapuslagi":
	case "inventaris":
		privacy.WriteInventory(os.Stdout)
		return nil
	case "kunci":
		seed := make([]byte, ed25519.SeedSize)
		rand.Read(seed)
		fmt.Println(base64.StdEncoding.EncodeToString(seed))
		return nil
	case "sehat":
		return service.Healthy(cmp.Or(os.Getenv("TIKET_ADDR"), ":8080"))
	default:
		return fmt.Errorf("perintah tidak dikenal: %q", cmd)
	}

	cfg, err := config.FromEnv()
	if err != nil {
		return err
	}
	log := observe.NewLog(cfg.Env == "production")

	switch cmd {
	case "mati":
		return deadLetters(cfg.AMQPURL, os.Args[2:])
	case "worker":
		if err := cfg.CheckWorker(); err != nil {
			return err
		}
	}

	// Dipasang sebelum basis data dibuka, supaya query-nya ikut terekam.
	name := "tiketkampus-" + cmd
	flush, err := observe.Tracing(context.Background(), name,
		web.Commit, cfg.TraceURL, cfg.TraceRatio)
	if err != nil {
		return err
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(),
			3*time.Second)
		defer cancel()
		if err := flush(ctx); err != nil {
			log.Warn("sisa trace tidak terkirim", "err", err)
		}
	}()

	pool, err := db.Open(context.Background(), cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close() // setelah server berhenti, tutup semua koneksi

	applied, err := db.Migrate(context.Background(), pool)
	if err != nil {
		return err
	}
	log.Info("migrasi selesai", "baru", applied)
	switch cmd {
	case "migrate":
		if cfg.AppDBPassword == "" {
			return nil
		}
		log.Info("menyiapkan peran tiket_app")
		return db.AppRole(context.Background(), pool, cfg.AppDBPassword)
	case "seed":
		if cfg.Env == "production" {
			return errors.New("seed menolak berjalan di produksi")
		}
		log.Info("mengisi data contoh")
		return db.Seed(context.Background(), pool)
	case "kabar":
		n, err := (&privacy.Service{DB: pool}).SendNewsletter(
			context.Background(), time.Now())
		log.Info("kabar acara dititipkan", "jumlah", n)
		return err
	case "laporan":
		return visits.Report(context.Background(), pool, os.Stdout,
			time.Now().AddDate(0, 0, -7))
	case "hapuslagi":
		n, err := (&privacy.Service{DB: pool}).EraseAgain(
			context.Background(), os.Stdin)
		log.Info("akun dihapus lagi", "jumlah", n)
		return err
	case "indeks", "evaluasi":
		if cfg.Assistant.Chat.BaseURL == "" {
			return errors.New("isi TIKET_LLM_URL lebih dulu")
		}
	}

	// ctx dibatalkan saat menerima Ctrl+C (SIGINT) atau SIGTERM,
	// sinyal yang dikirim systemd, Docker, dan Kubernetes saat berhenti.
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	if cfg.MetricsAddr != "" && (cmd == "serve" || cmd == "worker") {
		observe.Build(web.Commit)
		observe.Pool(pool)
		if cmd == "worker" {
			observe.Backups(ctx, pool)
		}
		if err := observe.Serve(ctx, cfg.MetricsAddr, log); err != nil {
			stop()
			return err
		}
	}
	switch cmd {
	case "indeks":
		defer stop()
		n, err := newSearch(cfg, pool).IndexAll(ctx)
		log.Info("indeks dihitung ulang", "acara", n)
		return err
	case "evaluasi":
		defer stop()
		return newAssistant(ctx, cfg, pool, log).Evaluate(ctx, os.Stdout)
	case "worker":
		defer stop()
		runWorker(ctx, cfg, pool, log)
		return nil
	}

	// Siaran stok: satu koneksi LISTEN untuk semua penonton.
	orders := order.NewPostgresRepository(pool)
	hub := stock.NewHub(orders.TicketTypes, log)
	var background sync.WaitGroup
	defer func() { stop(); background.Wait() }() // sebelum pool ditutup
	background.Go(func() { hub.Run(ctx) })
	background.Go(func() { stock.Listen(ctx, pool, hub) })
	if cfg.DebugAddr != "" { // pprof, hanya untuk mesin ini (Subbab 21.7)
		l, err := debug.Listen(cfg.DebugAddr)
		if err != nil {
			return err
		}
		background.Go(func() { debug.Serve(ctx, l, log) })
	}

	observe.Gauge("tiket_stock_watchers", "Penonton siaran stok.",
		func() float64 { return float64(hub.Count()) })

	var shared *redis.Client
	var events event.Repository = event.NewPostgresRepository(pool)
	if cfg.RedisURL != "" {
		if shared, err = cache.Open(cfg.RedisURL); err != nil {
			return fmt.Errorf("TIKET_REDIS_URL: %w", err)
		}
		defer func() { _ = shared.Close() }()
		events = event.NewCached(events, shared)
	}

	// Perakitan lapisan: repository → service → handler.
	app := &web.App{
		Events:  event.NewService(events, time.Now),
		Orders:  order.NewService(orders, time.Now),
		Privacy: &privacy.Service{DB: pool},
		Stock:   hub,
		Auth: auth.NewService(auth.NewPostgresRepository(pool),
			time.Now),
		// Cadangan lima detik untuk lonjakan singkat (mis. war tiket).
		Limiter: &web.RateLimiter{Shared: shared, Name: "orang",
			Rate:  rate.Limit(cfg.RateLimit),
			Burst: max(1, int(5*cfg.RateLimit))},
		// Pendaftaran akun, per alamat IP: longgar untuk Wi-Fi kampus.
		Guests: &web.RateLimiter{Shared: shared, Name: "alamat",
			Rate:  rate.Limit(cfg.RateLimit / 4),
			Burst: max(1, int(25*cfg.RateLimit))},
		CORSOrigins:  cfg.CORSOrigins,
		BaseURL:      cfg.BaseURL,
		Index:        cfg.Index,
		Visits:       &visits.Counter{DB: pool},
		Log:          log,
		WebDir:       cfg.WebDir,
		SecureCookie: cfg.Env == "production",
		BehindProxy:  cfg.BehindProxy,

		SecurityContact: cfg.SecurityContact,
		PrivacyContact:  cfg.PrivacyContact,
	}
	app.Dashboard = graph.NewHandler(dashboard.NewRepository(pool),
		cfg.Env == "production", log)
	if cfg.S3.Bucket != "" {
		files := storage.NewS3(cfg.S3)
		app.Posters = files
		app.FilesOrigin, err = files.Origin(context.Background())
		if err != nil {
			return err
		}
	} else {
		log.Warn("TIKET_S3_BUCKET kosong: fitur poster dimatikan")
	}
	if cfg.VAPIDPublicKey != "" {
		app.Push = push.NewService(pool, cfg.VAPIDPublicKey, time.Now)
	} else {
		log.Warn("TIKET_VAPID_PUBLIC_KEY kosong: pengingat dimatikan")
	}
	if cfg.Assistant.Chat.BaseURL != "" {
		app.Assistant = newAssistant(ctx, cfg, pool, log)
	} else {
		log.Warn("TIKET_LLM_URL kosong: asisten dimatikan")
	}
	if cfg.PassKey != nil {
		app.Orders.Pass = cfg.PassKey
		app.Gate = &gate.Service{DB: pool, Key: cfg.PassKey}
	} else {
		log.Warn("TIKET_PASS_KEY kosong: pintu masuk dimatikan")
	}
	if cfg.PaymentURL != "" {
		app.Payment = partner.NewPayments(cfg.PaymentURL, cfg.PaymentToken)
	} else {
		log.Warn("TIKET_PAYMENT_SERVICE kosong: pembayaran dimatikan")
	}
	if cfg.PartnerAddr != "" { // pintu untuk layanan notifikasi
		h := partner.Handler(pool, cfg.PartnerToken, cfg.BaseURL,
			cfg.PassKey, log)
		err := service.Listen(ctx, cfg.PartnerAddr, h, log)
		if err != nil {
			return err
		}
	}
	background.Go(func() {
		jobs.Every(ctx, 10*time.Second, log, "kunjungan disimpan",
			app.Visits.Save)
	})
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// Siaran stok tidak pernah selesai sendiri: lepaskan penontonnya
	// agar Shutdown tidak menunggu sampai batas waktunya habis.
	srv.RegisterOnShutdown(hub.Close)

	errCh := make(chan error, 1)
	go func() {
		log.Info("TiketKampus berjalan", "addr", cfg.Addr,
			"env", cfg.Env, "commit", web.Commit)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh: // gagal start, mis. port sudah dipakai
		return err
	case <-ctx.Done():
	}

	// Graceful shutdown: berhenti menerima koneksi baru, tunggu
	// request yang sedang berjalan selesai, paling lama ShutdownTimeout.
	log.Info("mematikan server", "batas", cfg.ShutdownTimeout)
	sctx, cancel := context.WithTimeout(context.Background(),
		cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil {
		return err
	}
	if err := <-errCh; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("server berhenti dengan bersih")
	return nil
}
