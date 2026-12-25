// Package config membaca konfigurasi dari variabel lingkungan.
package config

import (
	"cmp"
	"fmt"
	"math"
	"net/url"
	"os"
	"strings"
	"time"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/llm"
	"tiketkampus/internal/pass"
	"tiketkampus/internal/storage"
)

type Config struct {
	Addr            string         // alamat dengar, mis. ":8080"
	Env             string         // "development" atau "production"
	ShutdownTimeout time.Duration  // batas waktu graceful shutdown
	WebDir          string         // hasil build web-react/ (opsional)
	DatabaseURL     string         // mis. postgres://user:pass@host/db
	S3              storage.Config // kosong = fitur poster dimatikan
	VAPIDPublicKey  string         // kosong = pengingat dimatikan
	PassKey         *pass.Signer   // nil = e-tiket tanpa tanda tangan
	PaymentURL      string         // layanan pembayaran; kosong = dimatikan
	PaymentToken    string         // tanda pengenal kita di layanan itu
	PartnerAddr     string         // untuk layanan lain; kosong = mati
	PartnerToken    string         // yang harus mereka tunjukkan
	AMQPURL         string         // hanya dibutuhkan worker
	Assistant       Assistant      // URL kosong = asisten dimatikan
	CORSOrigins     []string       // mis. http://localhost:5173
	BaseURL         string         // alamat publik, tanpa / di akhir
	Index           bool           // boleh muncul di mesin pencari
	RateLimit       float64        // perubahan data per detik, per orang
	SecurityContact string         // mis. mailto:keamanan@kampus.example
	PrivacyContact  string         // alamat email untuk hak subjek data
	AppDBPassword   string         // kata sandi peran tiket_app (migrate)
	BehindProxy     bool           // hanya bila semua request lewat proxy kita
	RedisURL        string         // kosong = tanpa cache bersama
	MetricsAddr     string         // /metrics; kosong = mati
	TraceURL        string         // penerima OTLP; kosong = mati
	TraceRatio      float64        // bagian request yang direkam, 0-1
	DebugAddr       string         // pprof, mis. 127.0.0.1:6060; kosong = mati
}

// Assistant mengatur model bahasa dan model embedding. Keduanya boleh
// berada di alamat yang berbeda.
type Assistant struct {
	Chat, Embed llm.Client
	Price       assistant.Price
	Limits      assistant.Limits
}

// loadAssistant: bawaannya cocok untuk Ollama di komputer sendiri.
func loadAssistant(getenv func(string) string) (Assistant, error) {
	or := func(name, fallback string) string {
		return cmp.Or(getenv(name), fallback)
	}
	url, key := getenv("TIKET_LLM_URL"), getenv("TIKET_LLM_KEY")
	a := Assistant{
		Chat: llm.Client{BaseURL: url, Key: key,
			Model:  or("TIKET_LLM_MODEL", "qwen3.5:4b"),
			Effort: getenv("TIKET_LLM_EFFORT")},
		Embed: llm.Client{BaseURL: or("TIKET_EMBED_URL", url),
			Key:   getenv("TIKET_EMBED_KEY"),
			Model: or("TIKET_EMBED_MODEL", "embeddinggemma")},
	}
	if getenv("TIKET_EMBED_URL") == "" {
		a.Embed.Key = key // alamatnya sama, jadi kuncinya juga
	}
	// Harga model dalam dolar per sejuta token: masuk,cache,keluar.
	var in, cached, out, budget float64
	_, err := fmt.Sscanf(or("TIKET_LLM_PRICE", "0,0,0"), "%g,%g,%g",
		&in, &cached, &out)
	if err != nil || min(in, cached, out) < 0 {
		return a, fmt.Errorf("TIKET_LLM_PRICE: contoh 0.10,0.01,0.50")
	}
	a.Price = assistant.Price{Input: nano(in), Cached: nano(cached),
		Output: nano(out)}
	_, err = fmt.Sscanf(or("TIKET_LLM_BUDGET", "1"), "%g", &budget)
	if err != nil || budget < 0 {
		return a, fmt.Errorf("TIKET_LLM_BUDGET: dolar per hari, mis. 1")
	}
	a.Limits = assistant.Limits{PerUser: 30, Parallel: 4,
		Budget: int64(budget * 1e9)}
	return a, nil
}

// nano mengubah dolar per sejuta token menjadi nanodolar per token.
func nano(perMillion float64) int64 {
	return int64(math.Round(perMillion * 1000))
}

// Load membaca TIKET_* dari lingkungan; getenv disuntikkan agar
// fungsi ini mudah diuji tanpa mengubah lingkungan proses.
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Addr:            ":8080",
		Env:             "development",
		ShutdownTimeout: 10 * time.Second,
		BaseURL:         "http://localhost:8080",
		WebDir:          getenv("TIKET_WEB_DIR"),
		DatabaseURL:     getenv("TIKET_DATABASE_URL"),
		S3: storage.Config{
			Endpoint:  getenv("TIKET_S3_ENDPOINT"),
			Region:    getenv("TIKET_S3_REGION"),
			Bucket:    getenv("TIKET_S3_BUCKET"),
			AccessKey: getenv("TIKET_S3_ACCESS_KEY"),
			SecretKey: getenv("TIKET_S3_SECRET_KEY"),
		},
	}
	if c.S3.Region == "" {
		c.S3.Region = "us-east-1"
	}
	if c.S3.Bucket != "" &&
		(c.S3.AccessKey == "" || c.S3.SecretKey == "") {
		return c, fmt.Errorf("TIKET_S3_BUCKET diisi tanpa " +
			"TIKET_S3_ACCESS_KEY dan TIKET_S3_SECRET_KEY")
	}
	// Pasangan rahasianya ada di layanan notifikasi.
	c.VAPIDPublicKey = getenv("TIKET_VAPID_PUBLIC_KEY")
	if seeds := getenv("TIKET_PASS_KEY"); seeds != "" {
		var err error
		if c.PassKey, err = pass.NewSigner(seeds); err != nil {
			return c, fmt.Errorf("TIKET_PASS_KEY: %w", err)
		}
	}
	// Layanan lain (Bab 24). Alamat tanpa token yang layak ditolak.
	c.PaymentURL = getenv("TIKET_PAYMENT_SERVICE")
	c.PaymentToken = getenv("TIKET_PAYMENT_TOKEN")
	c.PartnerAddr = getenv("TIKET_PARTNER_ADDR")
	c.PartnerToken = getenv("TIKET_PARTNER_TOKEN")
	if c.PaymentURL != "" && len(c.PaymentToken) < 24 ||
		c.PartnerAddr != "" && len(c.PartnerToken) < 24 {
		return c, fmt.Errorf("TIKET_PAYMENT_TOKEN dan " +
			"TIKET_PARTNER_TOKEN: paling sedikit 24 karakter")
	}
	var err error
	if c.Assistant, err = loadAssistant(getenv); err != nil {
		return c, err
	}
	_, err = fmt.Sscanf(cmp.Or(getenv("TIKET_RATE_LIMIT"), "2"), "%g",
		&c.RateLimit)
	if err != nil || c.RateLimit <= 0 {
		return c, fmt.Errorf("TIKET_RATE_LIMIT: per detik, mis. 2")
	}
	c.AppDBPassword = getenv("TIKET_APP_DB_PASSWORD")
	if c.SecurityContact = getenv("TIKET_SECURITY_CONTACT"); strings.
		ContainsAny(c.SecurityContact, "\r\n") {
		return c, fmt.Errorf("TIKET_SECURITY_CONTACT: satu baris saja")
	}
	c.PrivacyContact = cmp.Or(getenv("TIKET_PRIVACY_CONTACT"),
		"privasi@kampus.example")
	c.BehindProxy = getenv("TIKET_BEHIND_PROXY") == "1"
	c.Index = getenv("TIKET_INDEX") == "1"
	c.DebugAddr = getenv("TIKET_DEBUG_ADDR")
	c.RedisURL = getenv("TIKET_REDIS_URL")
	c.MetricsAddr = getenv("TIKET_METRICS_ADDR")
	c.TraceURL = getenv("TIKET_TRACE_URL")
	_, err = fmt.Sscanf(cmp.Or(getenv("TIKET_TRACE_RATIO"), "0.05"), "%g",
		&c.TraceRatio)
	if err != nil || c.TraceRatio < 0 || c.TraceRatio > 1 {
		return c, fmt.Errorf("TIKET_TRACE_RATIO: 0 sampai 1, mis. 0.05")
	}
	c.AMQPURL = getenv("TIKET_AMQP_URL")
	if c.DatabaseURL == "" {
		return c, fmt.Errorf("TIKET_DATABASE_URL wajib diisi")
	}
	if v := getenv("TIKET_ADDR"); v != "" {
		c.Addr = v
	}
	if v := getenv("TIKET_ENV"); v != "" {
		if v != "development" && v != "production" {
			return c, fmt.Errorf("TIKET_ENV tidak dikenal: %q", v)
		}
		c.Env = v
	}
	// TIKET_CORS_ORIGINS: daftar origin dipisah koma yang boleh
	// memanggil API dari JavaScript di origin lain (Subbab 10.5).
	for _, o := range strings.Split(getenv("TIKET_CORS_ORIGINS"), ",") {
		if o = strings.TrimSpace(o); o == "" {
			continue
		}
		if !isOrigin(o) {
			return c, fmt.Errorf("TIKET_CORS_ORIGINS: origin tidak "+
				"valid: %q (contoh: https://app.kampus.example)", o)
		}
		c.CORSOrigins = append(c.CORSOrigins, o)
	}
	// TIKET_BASE_URL dipakai di tautan canonical dan pratinjau tautan.
	// Host dari request tidak dipakai karena dapat diisi siapa saja.
	if v := getenv("TIKET_BASE_URL"); v != "" {
		if !isOrigin(v) {
			return c, fmt.Errorf("TIKET_BASE_URL tidak valid: %q "+
				"(contoh: https://tiket.kampus.example)", v)
		}
		c.BaseURL = v
	} else if c.Env == "production" {
		return c, fmt.Errorf("TIKET_BASE_URL wajib diisi di produksi")
	}
	if v := getenv("TIKET_SHUTDOWN_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return c, fmt.Errorf("TIKET_SHUTDOWN_TIMEOUT: %w", err)
		}
		c.ShutdownTimeout = d
	}
	return c, nil
}

// CheckWorker memeriksa yang hanya dibutuhkan perintah worker.
func (c Config) CheckWorker() error {
	if c.AMQPURL == "" {
		return fmt.Errorf("worker membutuhkan TIKET_AMQP_URL")
	}
	return nil
}

// isOrigin memeriksa bentuk skema://host[:port], tanpa path.
func isOrigin(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") &&
		u.Host != "" && u.Path == "" && u.RawQuery == ""
}

// FromEnv adalah Load dengan lingkungan proses yang sebenarnya.
func FromEnv() (Config, error) { return Load(os.Getenv) }
