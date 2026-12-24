package cache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/redis/go-redis/v9"

	"tiketkampus/internal/observe"
	"tiketkampus/internal/testenv"
)

func open(t *testing.T) *redis.Client {
	c, err := Open(testenv.Start(t, testenv.Redis))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

// TestCache: dibaca sekali, dipakai ulang, dan dibaca lagi sesudah
// dibuang.
func TestCache(t *testing.T) {
	c := &Cache[int]{Redis: open(t), Name: t.Name(), TTL: time.Minute}
	source := 1
	load := func(context.Context) (int, error) { return source, nil }
	c.Drop(t.Context(), "x")
	for i, want := range []int{1, 1, 2} {
		if i == 2 {
			c.Drop(t.Context(), "x")
		}
		if v, err := c.Get(t.Context(), "x", load); v != want || err != nil {
			t.Errorf("baca %d: %d, %v", i, v, err)
		}
		source = 2
	}
	broken := errors.New("sumber rusak")
	_, err := c.Get(t.Context(), "y", func(context.Context) (int, error) {
		return 0, broken
	})
	if !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
	if n := c.Redis.Exists(t.Context(), t.Name()+":y").Val(); n != 0 {
		t.Error("kesalahan ikut disimpan")
	}
}

// asked menghitung pertanyaan ke cache, apa pun jawabannya.
func asked(name string) (n float64) {
	for _, result := range []string{"hit", "miss", "error"} {
		n += testutil.ToFloat64(observe.Cache.WithLabelValues(name, result))
	}
	return n
}

// TestHerd: seribu pembaca bersamaan, satu pembacaan. Orang pertama yang
// pergi tidak menggagalkan yang lain.
func TestHerd(t *testing.T) {
	c := &Cache[int]{Redis: open(t), Name: t.Name(), TTL: time.Minute}
	c.Drop(t.Context(), "x")
	before := asked(t.Name())
	var loads atomic.Int32
	started, finish := make(chan struct{}), make(chan struct{})
	load := func(ctx context.Context) (int, error) {
		if loads.Add(1) == 1 {
			close(started)
		}
		<-finish
		return 7, ctx.Err()
	}
	ctx, leave := context.WithCancel(t.Context())
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := c.Get(ctx, "x", load); !errors.Is(err,
			context.Canceled) {
			t.Errorf("yang pergi: %v", err)
		}
	})
	<-started
	for range 999 {
		wg.Go(func() {
			if v, err := c.Get(t.Context(), "x", load); v != 7 ||
				err != nil {
				t.Errorf("%d, %v", v, err)
			}
		})
	}
	leave()
	// Tunggu sampai keseribu pembaca selesai menanyai Redis, lalu beri
	// waktu untuk bergabung. Jeda saja tidak cukup di mesin yang sibuk.
	for asked(t.Name())-before < 1000 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	close(finish)
	wg.Wait()
	if n := loads.Load(); n != 1 {
		t.Errorf("sumber dibaca %d kali", n)
	}
}

// TestRedisDown: tanpa Redis hasilnya tetap benar dan tetap cepat.
func TestRedisDown(t *testing.T) {
	r, _ := Open("redis://127.0.0.1:1/0")
	defer r.Close()
	c := &Cache[int]{Redis: r, Name: t.Name(), TTL: time.Minute}
	start := time.Now()
	v, err := c.Get(t.Context(), "x",
		func(context.Context) (int, error) { return 3, nil })
	if v != 3 || err != nil {
		t.Errorf("%d, %v", v, err)
	}
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Errorf("menunggu Redis %v", d)
	}
}
