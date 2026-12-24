package web

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimiter membatasi request yang mengubah data per pengguna
// dengan algoritma token bucket: setiap pengguna punya ember berisi
// Burst token yang terisi kembali Rate token per detik. Hitungannya
// di memori proses; Bab 22 memindahkannya ke Redis agar berlaku di
// semua salinan server.
type RateLimiter struct {
	Rate  rate.Limit
	Burst int

	mu      sync.Mutex
	buckets map[int]*bucket
	sweep   time.Time
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

// allow mengambil satu token milik userID. Bila ember kosong, hasilnya
// lama tunggu sampai token berikutnya tersedia.
func (l *RateLimiter) allow(userID int, now time.Time) (bool,
	time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[int]*bucket{}
	}
	// Sesekali buang ember yang lama tidak dipakai; ember itu pasti
	// sudah penuh lagi, jadi membuangnya tidak mengubah perilaku.
	if now.Sub(l.sweep) > time.Minute {
		for id, b := range l.buckets {
			if now.Sub(b.seen) > time.Minute {
				delete(l.buckets, id)
			}
		}
		l.sweep = now
	}
	b := l.buckets[userID]
	if b == nil {
		b = &bucket{lim: rate.NewLimiter(l.Rate, l.Burst)}
		l.buckets[userID] = b
	}
	b.seen = now
	res := b.lim.ReserveN(now, 1)
	if d := res.DelayFrom(now); d > 0 {
		res.CancelAt(now) // tidak jadi dipakai: kembalikan tokennya
		return false, d
	}
	return true, 0
}

// rateLimit dipasang setelah loadUser. Request yang aman (GET, HEAD,
// OPTIONS) dan request tamu tidak dibatasi di sini; login punya
// pembatasnya sendiri sejak Bab 9.
func (a *App) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := currentUser(r)
		if a.Limiter == nil || !ok || r.Method == http.MethodGet ||
			r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		if allowed, wait := a.Limiter.allow(u.ID, time.Now()); !allowed {
			secs := int(math.Ceil(wait.Seconds()))
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeProblem(w, r, pRateLimited, "Coba lagi dalam "+
				strconv.Itoa(secs)+" detik.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
