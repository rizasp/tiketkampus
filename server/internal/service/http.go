package service

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/trace"

	"tiketkampus/internal/observe"
)

// Listen melayani h sampai ctx selesai, dengan batas waktu yang wajar.
func Listen(ctx context.Context, addr string, h http.Handler,
	log *slog.Logger) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: h,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: time.Minute}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(),
			5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	go func() {
		if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
			log.Error("pintu tertutup", "addr", addr, "err", err)
		}
	}()
	return nil
}

// Public membuka trace baru untuk setiap request. traceparent dari luar
// diabaikan: siapa pun dapat mengirimnya.
func Public(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := observe.Start(r.Context(), r.Method,
			trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		r = r.WithContext(ctx)
		h.ServeHTTP(w, r)
		span.SetName(r.Pattern) // pola rute, bukan path
	})
}

// Partners hanya melayani pemanggil yang menunjukkan token. Trace mereka
// dilanjutkan, karena sesudah itu kita tahu siapa pengirimnya.
func Partners(token string, h http.Handler) http.Handler {
	h = Public(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		given, ok := strings.CutPrefix(r.Header.Get("Authorization"),
			"Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(given),
			[]byte(token)) != 1 {
			http.Error(w, "token tidak dikenal", http.StatusUnauthorized)
			return
		}
		ctx := observe.Resume(r.Context(), r.Header.Get("traceparent"))
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Client memanggil satu layanan lain.
type Client struct {
	Base  string // mis. http://pembayaran:8092
	Token string
}

// ErrGone: yang ditanyakan sudah tidak ada. Mengulang tidak menolong.
var ErrGone = errors.New("sudah tidak ada")

// calls dipakai semua Client. Dua detik cukup untuk layanan di jaringan
// yang sama; yang lebih lama daripada itu dianggap mati.
var calls = &http.Client{Timeout: 2 * time.Second}

// Do mengirim in sebagai JSON (bila ada) dan membaca jawabannya ke out.
// Field yang tidak dikenal di jawaban dilewati.
func (c Client) Do(ctx context.Context, method, path string,
	in, out any) (err error) {
	ctx, span := observe.Start(ctx, "panggil "+method,
		trace.WithSpanKind(trace.SpanKindClient))
	defer func() { observe.End(span, err) }()
	var body io.Reader
	if in != nil {
		data, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.Base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("traceparent", observe.Carry(ctx))
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := calls.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound,
		res.StatusCode == http.StatusGone:
		return ErrGone
	case res.StatusCode >= 300:
		return fmt.Errorf("%s menjawab %s", c.Base, res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(out)
}
