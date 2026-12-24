// Package cache menyimpan hasil baca di Redis dengan pola cache-aside:
// lihat cache, bila tidak ada baca sumbernya, lalu titipkan hasilnya.
package cache

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"

	"tiketkampus/internal/observe"
)

// Open menyiapkan klien Redis. Batas waktunya pendek: cache yang lambat
// lebih buruk daripada tanpa cache.
func Open(url string) (*redis.Client, error) {
	opt, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	opt.DialTimeout = 200 * time.Millisecond
	opt.ReadTimeout = 50 * time.Millisecond
	opt.WriteTimeout = 50 * time.Millisecond
	opt.PoolTimeout = 50 * time.Millisecond
	// Bawaannya mencoba lima kali. Ketika Redis mati, setiap request
	// ikut menunggu semua percobaan itu, padahal sumber aslinya ada.
	opt.DialerRetries, opt.MaxRetries = 1, -1
	return redis.NewClient(opt), nil
}

// Cache menyimpan nilai berjenis T sebagai JSON.
type Cache[T any] struct {
	Redis *redis.Client
	Name  string // awalan kunci dan label metrik
	TTL   time.Duration

	flight singleflight.Group
}

// Get mengembalikan nilai key dari cache atau, bila tidak ada, dari
// load. Redis yang mati hanya membuat Get lebih lambat, tidak gagal.
func (c *Cache[T]) Get(ctx context.Context, key string,
	load func(context.Context) (T, error)) (T, error) {
	key = c.Name + ":" + key
	v, err := c.read(ctx, key)
	result := "hit"
	switch {
	case errors.Is(err, redis.Nil):
		result = "miss"
	case err != nil:
		result = "error"
	}
	observe.Cache.WithLabelValues(c.Name, result).Inc()
	if err == nil {
		return v, nil
	}
	// Seribu request untuk kunci yang sama cukup satu yang membaca.
	// Pembacaannya tidak ikut batal bila orang pertama pergi: yang
	// lain masih menunggu hasilnya.
	ch := c.flight.DoChan(key, func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx),
			5*time.Second)
		defer cancel()
		// Mungkin baru saja diisi, di antara dua baris di atas.
		if v, err := c.read(ctx, key); err == nil {
			return v, nil
		}
		v, err := load(ctx)
		if err == nil {
			c.write(ctx, key, v)
		}
		return v, err
	})
	select {
	case res := <-ch:
		v, _ := res.Val.(T)
		return v, res.Err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (c *Cache[T]) read(ctx context.Context, key string) (v T, err error) {
	b, err := c.Redis.Get(ctx, key).Bytes()
	if err == nil {
		err = json.Unmarshal(b, &v)
	}
	return v, err
}

func (c *Cache[T]) write(ctx context.Context, key string, v T) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	// Umurnya diacak sampai 20% lebih pendek, supaya kunci yang lahir
	// bersamaan tidak habis bersamaan.
	ttl := c.TTL - rand.N(c.TTL/5)
	c.Redis.Set(ctx, key, b, ttl) // gagal berarti dibaca lagi nanti
}

// Drop membuang kunci sesudah sumbernya berubah. Bila Redis sedang mati,
// nilai lamanya bertahan paling lama TTL.
func (c *Cache[T]) Drop(ctx context.Context, keys ...string) {
	for i := range keys {
		keys[i] = c.Name + ":" + keys[i]
	}
	if err := c.Redis.Del(ctx, keys...).Err(); err != nil {
		observe.Cache.WithLabelValues(c.Name, "error").Inc()
	}
}
