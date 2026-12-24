package eticket

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
)

func TestDeliver(t *testing.T) {
	pool := dbtest.New(t)
	ctx := t.Context()
	if err := db.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO orders (user_id,
		ticket_type_id, quantity, unit_price, status) VALUES
		(4, 3, 2, 75000, 'paid'), (4, 3, 1, 75000, 'pending')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO tickets (order_id, code)
		VALUES (1, 'TK-AAAAAAAAAAAA'), (1, 'TK-BBBBBBBBBBBB')`); err != nil {
		t.Fatal(err)
	}
	var mails []Mail
	down := errors.New("server surat mati")
	fail := down
	s := &Service{db: pool, domain: "tiket.example",
		baseURL: "https://tiket.example",
		send: func(_ context.Context, m Mail) error {
			mails = append(mails, m)
			return fail
		}}
	if err := s.Deliver(ctx, 1); !errors.Is(err, down) {
		t.Fatalf("kesalahan disembunyikan: %v", err)
	}
	fail = nil
	for range 3 { // pesan yang sama diantar tiga kali
		if err := s.Deliver(ctx, 1); err != nil {
			t.Fatal(err)
		}
	}
	if len(mails) != 2 || mails[0].ID != mails[1].ID {
		t.Errorf("%d email, seharusnya satu gagal dan satu berhasil",
			len(mails))
	}
	m := mails[0]
	if m.To != "rina@mhs.example" || !bytes.HasPrefix(m.PDF,
		[]byte("%PDF-")) || bytes.Count(m.PDF, []byte("/Type /Page\n")) != 2 {
		t.Errorf("email = %+v", m)
	}
	// Belum lunas, dan pesanan yang tidak ada.
	if errors.Join(s.Deliver(ctx, 2), s.Deliver(ctx, 99)) != nil ||
		len(mails) != 2 {
		t.Error("e-tiket terkirim untuk pesanan yang belum lunas")
	}
}

// smtp menjawab setiap perintah; RCPT TO dijawab dengan reply.
func smtp(t *testing.T, reply string) string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				fmt.Fprint(c, "220 siap\r\n")
				r := bufio.NewScanner(c)
				for r.Scan() {
					answer := "250 ok"
					if strings.HasPrefix(r.Text(), "RCPT") {
						answer = reply
					}
					io.WriteString(c, answer+"\r\n")
				}
			}()
		}
	}()
	return l.Addr().String()
}

func TestSendErrors(t *testing.T) {
	for reply, permanent := range map[string]bool{
		"550 5.1.1 alamat tidak dikenal": true,
		"451 4.7.1 coba lagi nanti":      false,
	} {
		ctx, stop := context.WithTimeout(t.Context(), 5*time.Second)
		m := Mailer{Addr: smtp(t, reply), From: "tiket@kampus.example"}
		err := m.Send(ctx, Mail{ID: "a@b", Name: "Rina",
			To: "rina@mhs.example", Subject: "s", Text: "t", File: "f.pdf"})
		stop()
		if err == nil || errors.Is(err, broker.ErrPermanent) != permanent {
			t.Errorf("%s: %v", reply, err)
		}
	}
}
