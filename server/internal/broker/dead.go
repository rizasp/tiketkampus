package broker

import (
	"context"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Dead mengunjungi pesan mati milik queue tanpa menghabiskannya. Bila
// again menjawab true, pesan itu dikembalikan ke antrean asalnya.
func (b *Broker) Dead(ctx context.Context, queue string,
	again func(Message) bool) error {
	ch, err := b.conn.Channel()
	if err != nil {
		return err
	}
	defer ch.Close() // yang belum diakui tetap di antrean mati
	if err := ch.Confirm(false); err != nil {
		return err
	}
	q, err := ch.QueueDeclarePassive(queue+".mati", true, false, false,
		false, nil)
	if err != nil {
		return err
	}
	// Hanya yang ada sekarang: pesan yang dikembalikan dapat gagal lagi
	// dan tiba di sini sebelum kita selesai.
	for range q.Messages {
		d, ok, err := ch.Get(queue+".mati", false)
		if err != nil || !ok {
			return err
		}
		m := toMessage(d)
		m.Key = d.RoutingKey
		if !again(m) {
			continue
		}
		// Exchange kosong mengirim langsung ke antrean bernama queue,
		// sehingga konsumen lain tidak menerimanya dua kali.
		w, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", queue,
			true, false, amqp.Publishing{MessageId: d.MessageId,
				ContentType: d.ContentType, Type: d.Type,
				DeliveryMode: amqp.Persistent, Timestamp: d.Timestamp,
				Body: d.Body})
		if err != nil {
			return err
		}
		if _, err := w.WaitContext(ctx); err != nil {
			return err
		}
		if err := d.Ack(false); err != nil { // baru dihapus di sini
			return err
		}
	}
	return nil
}
