package stock

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"tiketkampus/internal/order"
)

// newTestHub membaca sisa kuota dari left dan menghitung query-nya.
func newTestHub(ctx context.Context, left, queries *atomic.Int64) *Hub {
	h := NewHub(func(context.Context, int) ([]order.TicketType, error) {
		queries.Add(1)
		return []order.TicketType{{ID: 1, Left: int(left.Load())}}, nil
	}, slog.New(slog.DiscardHandler))
	go h.Run(ctx)
	return h
}

func TestHub(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var left, queries atomic.Int64
		left.Store(5)
		h := newTestHub(ctx, &left, &queries)

		// Seratus penonton, satu perubahan, satu query.
		var watchers []*Watcher
		for range 100 {
			w, err := h.Watch(7)
			if err != nil {
				t.Fatal(err)
			}
			watchers = append(watchers, w)
		}
		synctest.Wait()
		for _, w := range watchers {
			if got := (<-w.C)[0].Left; got != 5 {
				t.Fatalf("keadaan pertama = %d", got)
			}
		}
		// Penonton yang terlambat mendaftar dibaca di putaran kedua. Tunggu
		// sampai Run selesai dengan putaran itu dan jedanya.
		time.Sleep(3 * Pace)
		queries.Store(0)
		left.Store(4)
		h.Changed(7)
		h.Changed(8) // tanpa penonton: tidak dibaca
		synctest.Wait()
		if n := queries.Load(); n != 1 {
			t.Errorf("%d query, seharusnya 1", n)
		}

		// Penonton yang lambat hanya mendapat keadaan terbaru.
		left.Store(3)
		h.Changed(7)
		time.Sleep(Pace)
		synctest.Wait()
		if got := (<-watchers[0].C)[0].Left; got != 3 {
			t.Errorf("penonton lambat melihat %d, seharusnya 3", got)
		}
		// Kabar tanpa perubahan isi tidak diteruskan.
		h.Changed(7)
		time.Sleep(Pace)
		synctest.Wait()
		if len(watchers[0].C) != 0 {
			t.Error("keadaan yang sama dikirim dua kali")
		}

		h.Leave(watchers[1])
		h.Leave(watchers[1]) // kedua kali tidak berpengaruh
		if h.count != 99 {
			t.Errorf("penonton = %d, seharusnya 99", h.count)
		}
		h.Close()
		if _, open := <-watchers[0].C; open {
			t.Error("saluran seharusnya ditutup saat server berhenti")
		}
		if _, err := h.Watch(7); err != ErrFull {
			t.Errorf("Watch setelah Close: %v", err)
		}
	})
}

// TestPace: berapa pun pesanan yang masuk dalam satu detik, stoknya
// dibaca dan disiarkan paling banyak tiga kali.
func TestPace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var left, queries atomic.Int64
		h := newTestHub(ctx, &left, &queries)
		w, err := h.Watch(7)
		if err != nil {
			t.Fatal(err)
		}
		for range 500 { // satu pesanan setiap 2 milidetik
			left.Add(-1)
			h.Changed(7)
			time.Sleep(2 * time.Millisecond)
		}
		if n := queries.Load(); n > 3 {
			t.Errorf("%d kali dibaca dalam satu detik", n)
		}
		// Keadaan terakhir tidak pernah tertinggal.
		time.Sleep(Pace)
		if got := (<-w.C)[0].Left; got != -500 {
			t.Errorf("penonton melihat %d", got)
		}
	})
}
