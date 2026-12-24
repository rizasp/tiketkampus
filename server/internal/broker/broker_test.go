package broker

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"tiketkampus/internal/testenv"
)

func open(t *testing.T) *Broker {
	b, err := Open(testenv.Start(t, testenv.RabbitMQ))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { b.Close() })
	return b
}

// declare membuat antrean sekali pakai untuk satu test.
func declare(t *testing.T, b *Broker, q Queue) Queue {
	q.Name = fmt.Sprintf("test-%d", time.Now().UnixNano())
	q.Keys = []string{q.Name}
	if err := b.Declare(q); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ch, _ := b.conn.Channel()
		ch.QueueDelete(q.Name, false, false, false)
		ch.QueueDelete(q.Name+".mati", false, false, false)
	})
	return q
}

func TestRetryThenDead(t *testing.T) {
	b := open(t)
	q := declare(t, b, Queue{Retries: 2, Delay: 100 * time.Millisecond})
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()

	var flaky, poison, broken atomic.Int64
	go b.Consume(ctx, q.Name, 3, func(_ context.Context, m Message) error {
		switch m.ID {
		case "sekali-gagal":
			if flaky.Add(1) == 1 {
				return errors.New("jaringan")
			}
			return nil
		case "racun":
			poison.Add(1)
			return errors.New("selalu gagal")
		default:
			broken.Add(1)
			return fmt.Errorf("%w: isinya rusak", ErrPermanent)
		}
	})
	for _, id := range []string{"sekali-gagal", "racun", "rusak"} {
		err := b.Publish(ctx, Message{ID: id, Key: q.Name,
			Body: []byte("{}")})
		if err != nil {
			t.Fatal(err)
		}
	}
	dead := map[string]bool{}
	for len(dead) < 2 && ctx.Err() == nil {
		time.Sleep(100 * time.Millisecond)
		b.Dead(ctx, q.Name, func(m Message) bool {
			dead[m.ID] = true
			return false
		})
	}
	if !dead["racun"] || !dead["rusak"] || dead["sekali-gagal"] {
		t.Errorf("pesan mati: %v", dead)
	}
	if flaky.Load() != 2 || poison.Load() != 3 || broken.Load() != 1 {
		t.Errorf("dicoba %d, %d, %d kali", flaky.Load(), poison.Load(),
			broken.Load())
	}

	// Dikembalikan setelah penyebabnya diperbaiki.
	for broken.Load() < 2 && ctx.Err() == nil {
		b.Dead(ctx, q.Name, func(m Message) bool {
			return m.ID == "rusak"
		})
		time.Sleep(100 * time.Millisecond)
	}
	if broken.Load() != 2 {
		t.Error("pesan mati tidak diantar lagi")
	}
}

func TestPublishWithoutQueue(t *testing.T) {
	b := open(t)
	err := b.Publish(t.Context(), Message{ID: "x", Key: "tanpa.peminat"})
	if err == nil {
		t.Error("pesan tanpa antrean hilang diam-diam")
	}
}
