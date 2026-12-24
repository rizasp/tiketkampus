package web

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"testing"
	"testing/synctest"
	"time"

	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/stock"
)

// stuckRepo meniru basis data yang tidak menjawab.
type stuckRepo struct{ event.Repository }

func (stuckRepo) Get(ctx context.Context, _ int) (event.Event, error) {
	<-ctx.Done()
	return event.Event{}, ctx.Err()
}

// TestDeadline: request berakhir pada waktunya, bukan ikut menunggu.
// Jam synctest melompat, jadi test ini selesai seketika.
func TestDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newTestApp(t, func(a *App) {
			a.Events = event.NewService(stuckRepo{}, time.Now)
		})
		start := time.Now()
		rec := do(h, "GET", "/events/1", "", nil)
		if d := time.Since(start); rec.Code != 500 || d != patience {
			t.Errorf("status %d setelah %v", rec.Code, d)
		}
	})
}

// TestStreamOutlivesDeadline: siaran stok tidak ikut dibatasi, tetapi
// tetap berakhir ketika penontonnya pergi.
func TestStreamOutlivesDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log := slog.New(slog.DiscardHandler)
		hub := stock.NewHub(func(context.Context, int) (
			[]order.TicketType, error) {
			return []order.TicketType{{ID: 1, Name: "Umum"}}, nil
		}, log)
		go hub.Run(t.Context())
		h := newTestApp(t, func(a *App) { a.Stock = hub })
		ctx, leave := context.WithTimeout(t.Context(), time.Hour)
		defer leave()
		start := time.Now()
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(
			ctx, "GET", "/api/v1/events/1/ticket-types/stream", nil))
		if d := time.Since(start); d != time.Hour {
			t.Errorf("siaran berakhir setelah %v", d)
		}
	})
}
