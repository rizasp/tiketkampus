// Package stock menyiarkan sisa kuota tiket ke semua penonton acara.
package stock

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"tiketkampus/internal/order"
)

// MaxWatchers membatasi koneksi terbuka per salinan server.
const MaxWatchers = 10_000

// Pace adalah jeda antara dua siaran. Mata tidak dapat mengikuti angka
// yang berganti ratusan kali per detik, sedangkan server membayarnya
// untuk setiap penonton (Subbab 21.10).
const Pace = 500 * time.Millisecond

var ErrFull = errors.New("terlalu banyak penonton")

// Watcher menerima keadaan terbaru sisa kuota satu acara. C ditutup
// ketika server akan berhenti.
type Watcher struct {
	C       <-chan []order.TicketType
	c       chan []order.TicketType
	eventID int
	last    []order.TicketType // yang terakhir dikirim
}

type loadFunc func(ctx context.Context, eventID int) (
	[]order.TicketType, error)

// Hub menghubungkan satu kabar dari basis data dengan banyak penonton.
// Sebuah perubahan dibaca dengan satu query, berapa pun penontonnya.
type Hub struct {
	load loadFunc
	log  *slog.Logger
	wake chan struct{}

	mu       sync.Mutex
	watchers map[int]map[*Watcher]struct{} // menurut ID acara
	dirty    map[int]struct{}              // acara yang perlu dibaca
	count    int
	closed   bool
}

func NewHub(load loadFunc, log *slog.Logger) *Hub {
	return &Hub{load: load, log: log, wake: make(chan struct{}, 1),
		watchers: map[int]map[*Watcher]struct{}{},
		dirty:    map[int]struct{}{}}
}

// Watch mendaftarkan penonton baru. Keadaan pertama tiba lewat C, dari
// jalur yang sama dengan perubahan sesudahnya, sehingga urutannya
// selalu benar.
func (h *Hub) Watch(eventID int) (*Watcher, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.count >= MaxWatchers {
		return nil, ErrFull
	}
	c := make(chan []order.TicketType, 1)
	w := &Watcher{C: c, c: c, eventID: eventID}
	if h.watchers[eventID] == nil {
		h.watchers[eventID] = map[*Watcher]struct{}{}
	}
	h.watchers[eventID][w] = struct{}{}
	h.count++
	h.markLocked(eventID)
	return w, nil
}

// Count adalah banyaknya penonton saat ini.
func (h *Hub) Count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.count
}

// Leave wajib dipanggil saat penonton pergi.
func (h *Hub) Leave(w *Watcher) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.watchers[w.eventID]
	if _, ok := set[w]; !ok {
		return
	}
	delete(set, w)
	h.count--
	if len(set) == 0 {
		delete(h.watchers, w.eventID)
	}
}

// Changed dipanggil saat kuota sebuah acara berubah. Acara tanpa
// penonton diabaikan.
func (h *Hub) Changed(eventID int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.markLocked(eventID)
}

// ChangedAll dipakai setelah koneksi LISTEN sempat putus: kabar yang
// lewat selama itu tidak dikirim ulang oleh PostgreSQL.
func (h *Hub) ChangedAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id := range h.watchers {
		h.markLocked(id)
	}
}

func (h *Hub) markLocked(eventID int) {
	if len(h.watchers[eventID]) == 0 {
		return
	}
	h.dirty[eventID] = struct{}{} // seratus kabar tetap satu tanda
	select {
	case h.wake <- struct{}{}:
	default: // Run sudah dibangunkan
	}
}

// Run membaca acara yang berubah sampai ctx selesai. Setelah satu
// putaran ia beristirahat selama Pace; semua kabar yang datang selama
// itu digabung ke putaran berikutnya.
func (h *Hub) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-h.wake:
		}
		for id := range h.take() {
			types, err := h.load(ctx, id)
			if err != nil {
				h.log.Error("membaca sisa kuota", "event", id, "err", err)
				continue
			}
			h.send(id, types)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(Pace):
		}
	}
}

// take mengambil semua acara yang ditandai sejauh ini.
func (h *Hub) take() map[int]struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	dirty := h.dirty
	h.dirty = map[int]struct{}{}
	return dirty
}

// send tidak pernah menunggu penonton yang lambat: keadaan lama yang
// belum sempat diambil diganti dengan yang terbaru.
func (h *Hub) send(eventID int, types []order.TicketType) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for w := range h.watchers[eventID] {
		if w.last != nil && slices.Equal(w.last, types) {
			continue
		}
		w.last = types
		select {
		case <-w.c:
		default:
		}
		w.c <- types
	}
}

// Close melepas semua penonton agar graceful shutdown tidak menunggu
// respons yang memang tidak pernah selesai.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	for _, set := range h.watchers {
		for w := range set {
			close(w.c)
		}
	}
	h.watchers, h.count = map[int]map[*Watcher]struct{}{}, 0
}
