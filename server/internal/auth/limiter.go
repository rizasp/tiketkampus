package auth

import (
	"sync"
	"time"
)

// limiter membatasi percobaan login gagal per kunci (email atau IP)
// dalam jendela waktu tetap. Datanya di memori proses, jadi setiap
// salinan server menghitung sendiri; untuk banyak salinan, pindahkan
// hitungan ke Redis (Latihan 14).
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  map[string]window
}

type window struct {
	count int
	reset time.Time
}

func newLimiter(max int, w time.Duration) *limiter {
	return &limiter{max: max, window: w, fails: map[string]window{}}
}

// blocked melaporkan apakah kunci sedang diblokir, dan sampai kapan.
func (l *limiter) blocked(key string, now time.Time) (bool, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.fails[key]
	if !ok || now.After(w.reset) {
		return false, time.Time{}
	}
	return w.count >= l.max, w.reset
}

func (l *limiter) fail(key string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.fails) > 10000 { // jangan biarkan map tumbuh tanpa batas
		for k, v := range l.fails {
			if now.After(v.reset) {
				delete(l.fails, k)
			}
		}
	}
	w := l.fails[key]
	if now.After(w.reset) {
		w = window{reset: now.Add(l.window)}
	}
	w.count++
	l.fails[key] = w
}

func (l *limiter) success(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}
