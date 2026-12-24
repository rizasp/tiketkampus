package web

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/stock"
)

// TestStockStream memakai server sungguhan dengan batas waktu yang
// sangat pendek: aliran harus tetap hidup melewatinya.
func TestStockStream(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	var left atomic.Int64
	left.Store(5)
	hub := stock.NewHub(func(context.Context, int) ([]order.TicketType,
		error) {
		return []order.TicketType{{ID: 1, Name: "Umum",
			Left: int(left.Load())}}, nil
	}, log)
	go hub.Run(t.Context())
	app := &App{Events: event.NewService(event.NewMemoryRepository(
		event.SeedAt(time.Now())), time.Now), Stock: hub, Log: log}
	srv := httptest.NewUnstartedServer(app.Handler())
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Config.RegisterOnShutdown(hub.Close)
	srv.Start()
	defer srv.Close()

	res, err := http.Get(srv.URL + "/api/v1/events/1/ticket-types/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	lines := bufio.NewScanner(res.Body)
	expect := func(want string) {
		t.Helper()
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "data: ") {
				if !strings.Contains(lines.Text(), want) {
					t.Fatalf("%s tidak memuat %s", lines.Text(), want)
				}
				return
			}
		}
		t.Fatalf("aliran berakhir sebelum %s: %v", want, lines.Err())
	}
	expect(`"remaining":5`)
	time.Sleep(500 * time.Millisecond) // melewati kedua batas waktu
	left.Store(4)
	hub.Changed(1)
	expect(`"remaining":4`)

	// Shutdown selesai segera walaupun penontonnya masih tersambung.
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := srv.Config.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	if _, err := io.ReadAll(res.Body); err != nil {
		t.Errorf("aliran tidak ditutup dengan rapi: %v", err)
	}
}

func TestStockStreamErrors(t *testing.T) {
	h := newTestApp(t) // Stock = nil
	for path, want := range map[string]int{
		"/api/v1/events/1/ticket-types/stream":   503,
		"/api/v1/events/999/ticket-types/stream": 404,
	} {
		if rec := do(h, "GET", path, "", nil); rec.Code != want {
			t.Errorf("%s: %d, seharusnya %d", path, rec.Code, want)
		}
	}
}
