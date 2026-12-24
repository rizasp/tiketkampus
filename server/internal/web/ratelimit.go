package web

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RateLimiter membatasi request per pengguna atau per alamat IP
// dengan algoritma token bucket: setiap kunci punya ember berisi
// Burst token yang terisi kembali Rate token per detik. Hitungannya
// di memori proses; Bab 22 memindahkannya ke Redis agar berlaku di
// semua salinan server.
type RateLimiter struct {
	Rate  rate.Limit
	Burst int

	mu      sync.Mutex
	buckets map[any]*bucket // kunci: ID pengguna atau alamat IP
	sweep   time.Time
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

// allow mengambil satu token milik key. Bila ember kosong, hasilnya
// lama tunggu sampai token berikutnya tersedia.
func (l *RateLimiter) allow(key any, now time.Time) (bool,
	time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.buckets == nil {
		l.buckets = map[any]*bucket{}
	}
	// Sesekali buang ember yang lama tidak dipakai. Selama full, ember
	// pasti penuh lagi, jadi membuangnya tidak mengubah perilaku.
	full := time.Minute
	if l.Rate > 0 {
		full = time.Duration(float64(l.Burst) / float64(l.Rate) * 1e9)
	}
	if now.Sub(l.sweep) > full {
		for id, b := range l.buckets {
			if now.Sub(b.seen) > full {
				delete(l.buckets, id)
			}
		}
		l.sweep = now
	}
	b := l.buckets[key]
	if b == nil {
		b = &bucket{lim: rate.NewLimiter(l.Rate, l.Burst)}
		l.buckets[key] = b
	}
	b.seen = now
	res := b.lim.ReserveN(now, 1)
	if d := res.DelayFrom(now); d > 0 {
		res.CancelAt(now) // tidak jadi dipakai: kembalikan tokennya
		return false, d
	}
	return true, 0
}

// spend mengambil satu token dari l, atau menjawab 429.
func (a *App) spend(w http.ResponseWriter, r *http.Request,
	l *RateLimiter, key any) bool {
	if l == nil {
		return true
	}
	ok, wait := l.allow(key, time.Now())
	if !ok {
		secs := strconv.Itoa(int(math.Ceil(wait.Seconds())))
		w.Header().Set("Retry-After", secs)
		a.security(r, "excess_rate_limit_exceeded")
		writeProblem(w, r, pRateLimited, "Coba lagi dalam "+secs+
			" detik.")
	}
	return ok
}

// rateLimit dipasang setelah loadUser. Request yang aman (GET, HEAD,
// OPTIONS) dan request tamu tidak dibatasi di sini; login punya
// pembatasnya sendiri sejak Bab 9.
func (a *App) rateLimit(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := currentUser(r)
		safe := r.Method == http.MethodGet ||
			r.Method == http.MethodHead || r.Method == http.MethodOptions
		if !ok || safe || a.spend(w, r, a.Limiter, u.ID) {
			next.ServeHTTP(w, r)
		}
	})
}

// perIP membatasi satu rute yang terbuka untuk tamu. Batasnya longgar:
// satu alamat dapat mewakili seluruh pengguna Wi-Fi kampus.
func (a *App) perIP(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.spend(w, r, a.Guests, a.clientIP(r)) {
			h(w, r)
		}
	}
}
