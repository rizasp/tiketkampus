package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/time/rate"

	"tiketkampus/internal/observe"
)

// RateLimiter membatasi request per pengguna atau per alamat IP
// dengan algoritma token bucket: setiap kunci punya ember berisi
// Burst token yang terisi kembali Rate token per detik. Hitungannya
// disimpan di Redis (Shared), sehingga berlaku di semua salinan server
// dan tidak hilang saat deploy. Tanpa Redis, atau selama Redis mati,
// setiap proses menghitung sendiri.
type RateLimiter struct {
	Rate   rate.Limit
	Burst  int
	Shared *redis.Client // nil = hanya di memori
	Name   string        // awalan kunci di Redis

	mu      sync.Mutex
	buckets map[any]*bucket // kunci: ID pengguna atau alamat IP
	sweep   time.Time
}

type bucket struct {
	lim  *rate.Limiter
	seen time.Time
}

// take menyimpan satu angka per kunci: kapan embernya penuh lagi. Script
// Lua berjalan utuh di Redis, jadi dua server tidak dapat mengambil token
// yang sama. Jamnya jam Redis, sebab jam server dapat berbeda-beda.
var take = redis.NewScript(`
	local each, burst = tonumber(ARGV[1]), tonumber(ARGV[2])
	local t = redis.call('TIME')
	local now = t[1] * 1000000 + t[2]
	local full = math.max(tonumber(redis.call('GET', KEYS[1]) or 0), now)
	local wait = full + each - now - each * burst
	if wait > 0 then return wait end
	redis.call('SET', KEYS[1], string.format('%.0f', full + each),
		'PX', math.ceil((full + each - now) / 1000))
	return 0`)

// allow mengambil satu token milik key. Bila ember kosong, hasilnya
// lama tunggu sampai token berikutnya tersedia.
func (l *RateLimiter) allow(ctx context.Context, key any,
	now time.Time) (bool, time.Duration) {
	if l.Shared != nil && l.Rate > 0 {
		wait, err := take.Run(ctx, l.Shared,
			[]string{fmt.Sprintf("laju:%s:%v", l.Name, key)},
			int64(1e6/float64(l.Rate)), l.Burst).Int64()
		if err == nil {
			return wait <= 0, time.Duration(wait) * time.Microsecond
		}
		observe.Cache.WithLabelValues("laju", "error").Inc()
	}
	return l.allowLocal(key, now)
}

func (l *RateLimiter) allowLocal(key any, now time.Time) (bool,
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
	ok, wait := l.allow(r.Context(), key, time.Now())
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
