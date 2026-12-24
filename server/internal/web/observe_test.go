package web

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"golang.org/x/time/rate"

	"tiketkampus/internal/cache"
	"tiketkampus/internal/event"
	"tiketkampus/internal/observe"
	"tiketkampus/internal/testenv"
)

func init() {
	_, _ = observe.Tracing(context.Background(), "tes", "dev", "", 0)
}

// TestObserved: satu nomor untuk header, badan kesalahan, dan log; satu
// nama rute untuk semua ID.
func TestObserved(t *testing.T) {
	var out bytes.Buffer
	h := newTestApp(t, func(a *App) {
		a.Log = slog.New(observe.LogHandler{
			Handler: slog.NewJSONHandler(&out, nil)})
	})
	const route = "GET /api/v1/events/{id}"
	count := func() int { return testutil.CollectAndCount(observe.Requests) }
	do(h, "GET", "/api/v1/events/98", "", nil)
	before := count()
	evil := "00-11111111111111111111111111111111-2222222222222222-01"
	out.Reset()
	rec := do(h, "GET", "/api/v1/events/99", "", nil,
		"traceparent: "+evil)
	do(h, "GET", "/api/v1/events/100", "", nil)
	if n := count(); n != before {
		t.Errorf("ID baru membuat %d deret baru", n-before)
	}

	id := rec.Header().Get("X-Request-Id")
	if len(id) != 32 || strings.Contains(evil, id) {
		t.Errorf("X-Request-Id = %q", id)
	}
	var p Problem
	var line struct {
		TraceID string `json:"trace_id"`
		Route   string
		Status  int
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	first, _, _ := strings.Cut(out.String(), "\n")
	_ = json.Unmarshal([]byte(first), &line)
	if p.RequestID != id || line.TraceID != id || line.Route != route ||
		line.Status != 404 {
		t.Errorf("%s: badan %q, log %+v", id, p.RequestID, line)
	}
}

// TestPatience: ketika basis data tidak menjawab, request berakhir
// sebagai kesalahan server pada waktunya, bukan ikut menunggu.
type stuckRepo struct{ event.Repository }

func (stuckRepo) Get(ctx context.Context, _ int) (event.Event, error) {
	<-ctx.Done()
	return event.Event{}, ctx.Err()
}

func TestPatience(t *testing.T) {
	old := patience
	patience = 50 * time.Millisecond
	t.Cleanup(func() { patience = old })
	h := newTestApp(t, func(a *App) {
		a.Events = event.NewService(stuckRepo{}, time.Now)
	})
	start := time.Now()
	rec := do(h, "GET", "/events/1", "", nil)
	if d := time.Since(start); rec.Code != 500 || d > 5*time.Second {
		t.Errorf("status %d, %v", rec.Code, d)
	}
}

// TestLeft: pengunjung yang pergi dicatat 499, bukan kesalahan server.
func TestLeft(t *testing.T) {
	ctx, leave := context.WithCancel(t.Context())
	r := httptest.NewRequest("GET", "/", nil).WithContext(ctx)
	s := &statusRecorder{status: 500}
	if got := s.code(r); got != 500 {
		t.Errorf("masih menunggu: %d", got)
	}
	leave()
	if got := s.code(r); got != 499 {
		t.Errorf("sudah pergi: %d", got)
	}
	var out bytes.Buffer
	a := &App{Log: slog.New(slog.NewTextHandler(&out, nil))}
	a.serverError(httptest.NewRecorder(), r, ctx.Err())
	if out.Len() > 0 {
		t.Errorf("log: %s", &out)
	}
}

// TestSharedLimit: dua server berbagi satu jatah. Bila Redis mati,
// masing-masing kembali menghitung sendiri.
func TestSharedLimit(t *testing.T) {
	r, err := cache.Open(testenv.Start(t, testenv.Redis))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	limiter := func() *RateLimiter {
		return &RateLimiter{Rate: rate.Limit(0.5), Burst: 6, Shared: r,
			Name: t.Name()}
	}
	key := time.Now().UnixNano()
	servers := []*RateLimiter{limiter(), limiter()}
	allowed := 0
	var wait time.Duration
	for i := range 10 {
		ok, d := servers[i%2].allow(t.Context(), key, time.Now())
		if ok {
			allowed++
		} else {
			wait = d
		}
	}
	if allowed != 6 || wait <= 0 || wait > 2*time.Second {
		t.Errorf("%d lolos, tunggu %v", allowed, wait)
	}
	down, _ := cache.Open("redis://127.0.0.1:1/0")
	defer down.Close()
	l := limiter()
	l.Shared = down
	for i := range 7 {
		if ok, _ := l.allow(t.Context(), key, time.Now()); ok != (i < 6) {
			t.Errorf("percobaan %d: %v", i, ok)
		}
	}
}
