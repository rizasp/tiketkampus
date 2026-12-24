package observe

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Label hanya boleh bernilai dari daftar yang kita tentukan sendiri.
// ID pengguna, alamat, dan path mentah tidak pernah menjadi label:
// setiap nilai baru adalah satu deret baru yang disimpan selamanya.
var (
	// Batas 0,3 dan 0,5 detik adalah batas SLO (docs/pantau.md).
	// Persentase "di bawah 500 ms" hanya tepat bila 0,5 ada di sini.
	Requests = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_server_request_duration_seconds",
		Help: "Lama melayani satu request.",
		Buckets: []float64{.005, .01, .025, .05, .1, .3, .5, 1, 2.5, 5,
			10},
	}, []string{"route", "code"})

	InFlight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "http_server_active_requests",
		Help: "Request yang sedang dilayani, tanpa siaran stok.",
	})

	Orders = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tiket_orders_total",
		Help: "Percobaan memesan menurut hasilnya.",
	}, []string{"result"})

	Security = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tiket_security_events_total",
		Help: "Kejadian keamanan (Subbab 19.9).",
	}, []string{"event"})

	HashWait = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "tiket_password_wait_seconds",
		Help:    "Lama menunggu giliran memeriksa kata sandi.",
		Buckets: []float64{.01, .05, .1, .5, 1, 2, 3},
	})

	Cache = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tiket_cache_total",
		Help: "Pembacaan cache: hit, miss, atau error.",
	}, []string{"cache", "result"})

	Jobs = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "tiket_job_duration_seconds",
		Help:    "Lama satu pekerjaan worker.",
		Buckets: []float64{.01, .05, .1, .5, 1, 5, 30},
	}, []string{"queue", "result"})
)

// Gauge mendaftarkan angka yang dibaca saat Prometheus bertanya.
func Gauge(name, help string, read func() float64) {
	promauto.NewGaugeFunc(prometheus.GaugeOpts{Name: name, Help: help},
		read)
}

// Pool melaporkan kolam koneksi basis data dan lamanya orang mengantre
// untuk mendapat koneksi.
func Pool(p *pgxpool.Pool) {
	Gauge("tiket_db_connections_used", "Koneksi yang sedang dipakai.",
		func() float64 { return float64(p.Stat().AcquiredConns()) })
	Gauge("tiket_db_connections_max", "Ukuran kolam koneksi.",
		func() float64 { return float64(p.Stat().MaxConns()) })
	promauto.NewCounterFunc(prometheus.CounterOpts{
		Name: "tiket_db_wait_seconds_total",
		Help: "Jumlah waktu menunggu koneksi.",
	}, func() float64 { return p.Stat().EmptyAcquireWaitTime().Seconds() })
}

// Build menandai versi yang berjalan, supaya perubahan grafik dapat
// dicocokkan dengan deploy.
func Build(commit string) {
	promauto.NewGaugeVec(prometheus.GaugeOpts{Name: "tiket_build_info",
		Help: "Selalu 1; versinya ada di label."},
		[]string{"commit"}).WithLabelValues(commit).Set(1)
}

// Serve membuka /metrics di alamat tersendiri sampai ctx selesai. Proxy
// tidak meneruskan alamat ini: angka penjualan bukan untuk umum.
func Serve(ctx context.Context, addr string, log *slog.Logger) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.Handler())
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	go func() {
		err := srv.Serve(l)
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("metrik berhenti", "err", err)
		}
	}()
	return nil
}
