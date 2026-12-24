// Package debug menyajikan profil pprof di alamat yang terpisah dari
// aplikasi, sehingga tidak pernah dapat dijangkau pengunjung.
package debug

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"time"
)

// Listen membuka addr. Alamat yang dapat dijangkau dari luar mesin
// ditolak: profil memuat nama fungsi, baris perintah, dan isi memori.
func Listen(addr string) (net.Listener, error) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("TIKET_DEBUG_ADDR: %w", err)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("TIKET_DEBUG_ADDR: %q bukan loopback, "+
			"pakai 127.0.0.1", host)
	}
	return net.Listen("tcp", addr)
}

// Handler memasang pprof di mux sendiri. Mengimpor net/http/pprof juga
// mendaftarkannya di http.DefaultServeMux, yang tidak pernah kita pakai.
func Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	return mux
}

// Serve berjalan sampai ctx selesai.
func Serve(ctx context.Context, l net.Listener, log *slog.Logger) {
	srv := &http.Server{Handler: Handler(),
		ReadHeaderTimeout: 5 * time.Second}
	defer context.AfterFunc(ctx, func() { _ = srv.Close() })()
	log.Info("pprof terbuka", "addr", l.Addr().String())
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		log.Error("pprof berhenti", "err", err)
	}
}
