// Package broker membungkus RabbitMQ: satu exchange untuk semua event,
// satu antrean untuk setiap konsumen, dan satu antrean untuk pesan
// yang terus gagal.
package broker

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	exchange = "tiketkampus"
	dead     = "tiketkampus.mati"
)

// Queue menggambarkan satu konsumen.
type Queue struct {
	Name    string
	Keys    []string      // jenis pesan yang diminati, mis. "order.paid"
	Retries int           // pengulangan sebelum pesan disisihkan
	Delay   time.Duration // jeda pertama; bertambah setiap kali gagal
	Single  bool          // satu konsumen aktif: urutan terjaga
}

type Message struct {
	ID    string // sama pada setiap pengiriman ulang
	Key   string // jenis pesan
	Body  []byte
	Tries int    // berapa kali pernah gagal
	Trace string // posisi trace pengirimnya (Subbab 22.7), atau ""
}

// ErrPermanent menandai kegagalan yang tidak akan sembuh oleh waktu.
var ErrPermanent = errors.New("gagal tetap")

type Broker struct {
	conn    *amqp.Connection
	mu      sync.Mutex // satu pengirim pada satu waktu
	pub     *amqp.Channel
	returns chan amqp.Return
}

func Open(url string) (*Broker, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, err
	}
	ch, err := conn.Channel()
	if err == nil {
		err = ch.Confirm(false) // broker mengakui setiap pesan
	}
	if err == nil {
		err = ch.ExchangeDeclare(exchange, "topic", true, false, false,
			false, nil)
	}
	if err == nil {
		err = ch.ExchangeDeclare(dead, "direct", true, false, false,
			false, nil)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return &Broker{conn: conn, pub: ch,
		returns: ch.NotifyReturn(make(chan amqp.Return, 1000))}, nil
}

func (b *Broker) Close() error { return b.conn.Close() }

// Declare membuat antrean, pengikatnya, dan antrean pesan matinya.
// Aman dipanggil berulang selama argumennya tidak berubah.
func (b *Broker) Declare(q Queue) error {
	ch, err := b.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close()
	_, err = ch.QueueDeclare(q.Name, true, false, false, false, amqp.Table{
		"x-queue-type":              "quorum",
		"x-single-active-consumer":  q.Single,
		"x-delivery-limit":          q.Retries,
		"x-delayed-retry-type":      "failed",
		"x-delayed-retry-min":       q.Delay.Milliseconds(),
		"x-delayed-retry-max":       (10 * q.Delay).Milliseconds(),
		"x-dead-letter-exchange":    dead,
		"x-dead-letter-routing-key": q.Name,
		"x-dead-letter-strategy":    "at-least-once",
		"x-overflow":                "reject-publish",
	})
	if err != nil {
		return err
	}
	for _, key := range q.Keys {
		err := ch.QueueBind(q.Name, key, exchange, false, nil)
		if err != nil {
			return err
		}
	}
	name := q.Name + ".mati"
	if _, err = ch.QueueDeclare(name, true, false, false, false,
		amqp.Table{"x-queue-type": "quorum"}); err != nil {
		return err
	}
	return ch.QueueBind(name, q.Name, dead, false, nil)
}

// Publish baru kembali setelah broker menyimpan semua pesannya. Bila
// hasilnya kesalahan, sebagian mungkin sudah tersimpan: kirim ulang
// semuanya dengan ID yang sama.
func (b *Broker) Publish(ctx context.Context, msgs ...Message) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var waits []*amqp.DeferredConfirmation
	for _, m := range msgs {
		w, err := b.pub.PublishWithDeferredConfirmWithContext(ctx,
			exchange, m.Key, true, false, amqp.Publishing{
				MessageId:    m.ID,
				ContentType:  "application/json",
				DeliveryMode: amqp.Persistent,
				Timestamp:    time.Now(),
				Headers:      amqp.Table{"traceparent": m.Trace},
				Body:         m.Body,
			})
		if err != nil {
			return err
		}
		waits = append(waits, w)
	}
	for _, w := range waits {
		switch ok, err := w.WaitContext(ctx); {
		case err != nil:
			return err
		case !ok:
			return errors.New("broker menolak pesan")
		}
	}
	select {
	case r := <-b.returns: // tiba sebelum pengakuannya
		return fmt.Errorf("tidak ada antrean untuk %q", r.RoutingKey)
	default:
		return nil
	}
}

// Consume menjalankan handle untuk setiap pesan, paling banyak workers
// sekaligus, sampai ctx selesai atau koneksinya putus. Pesan yang
// sedang dikerjakan diselesaikan dulu.
func (b *Broker) Consume(ctx context.Context, queue string, workers int,
	handle func(context.Context, Message) error) error {
	ch, err := b.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close() // pesan yang belum diakui kembali ke antrean
	// Broker menitipkan paling banyak sekian pesan yang belum diakui.
	if err := ch.Qos(workers, 0, false); err != nil {
		return err
	}
	inbox, err := ch.ConsumeWithContext(ctx, queue, "", false, false,
		false, false, nil)
	if err != nil {
		return err
	}
	var wg sync.WaitGroup
	defer wg.Wait()
	for range workers {
		wg.Go(func() {
			for d := range inbox {
				if ctx.Err() != nil {
					return // belum dimulai: biarkan kembali ke antrean
				}
				settle(d, handle(context.WithoutCancel(ctx), toMessage(d)))
			}
		})
	}
	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return errors.New("koneksi ke broker terputus")
}

func toMessage(d amqp.Delivery) Message {
	tries, _ := d.Headers["x-delivery-count"].(int64)
	trace, _ := d.Headers["traceparent"].(string)
	return Message{ID: d.MessageId, Key: d.RoutingKey, Body: d.Body,
		Tries: int(tries), Trace: trace}
}

// settle memberi tahu broker nasib satu pesan. Reject, bukan Nack:
// hanya Reject dan koneksi putus yang dihitung sebagai kegagalan.
func settle(d amqp.Delivery, err error) {
	switch {
	case err == nil:
		d.Ack(false)
	case errors.Is(err, ErrPermanent):
		d.Reject(false) // langsung ke antrean pesan mati
	default:
		d.Reject(true) // diantar lagi setelah jeda
	}
}
