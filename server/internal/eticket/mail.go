package eticket

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/wneessen/go-mail"

	"tiketkampus/internal/broker"
	"tiketkampus/internal/observe"
)

// Mailer adalah alamat server surat. User kosong = tanpa login dan
// boleh tanpa TLS, hanya untuk Mailpit di komputer sendiri.
type Mailer struct {
	Addr     string // host:port
	User     string
	Password string
	From     string
}

type Mail struct {
	ID, Name, To, Subject, Text, File string
	PDF                               []byte
	Unsubscribe                       string // alamat berhenti, atau ""
}

// Domain adalah bagian belakang alamat pengirim, untuk Message-ID.
func (m Mailer) Domain() string {
	return m.From[strings.LastIndex(m.From, "@")+1:]
}

// Send menyerahkan satu email. Alamat yang ditolak server surat
// ditandai gagal tetap; sisanya layak dicoba lagi.
func (m Mailer) Send(ctx context.Context, e Mail) (err error) {
	ctx, span := observe.Start(ctx, "kirim email")
	defer func() { observe.End(span, err) }()
	msg := mail.NewMsg()
	if err := errors.Join(msg.FromFormat("TiketKampus", m.From),
		msg.AddToFormat(e.Name, e.To)); err != nil {
		return fmt.Errorf("%w: %w", broker.ErrPermanent, err)
	}
	msg.Subject(e.Subject)
	msg.SetMessageIDWithValue(e.ID)
	msg.SetDate()
	msg.SetBodyString(mail.TypeTextPlain, e.Text)
	if e.Unsubscribe != "" { // tombol "berhenti" di aplikasi email
		msg.SetGenHeader("List-Unsubscribe", "<"+e.Unsubscribe+">")
		msg.SetGenHeader("List-Unsubscribe-Post",
			"List-Unsubscribe=One-Click")
	}
	if e.PDF != nil {
		err := msg.AttachReader(e.File, bytes.NewReader(e.PDF),
			mail.WithFileContentType("application/pdf"))
		if err != nil {
			return err
		}
	}

	host, port, err := net.SplitHostPort(m.Addr)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(port)
	opts := []mail.Option{mail.WithPort(n),
		mail.WithTimeout(10 * time.Second),
		mail.WithTLSPolicy(mail.TLSOpportunistic)}
	if m.User != "" {
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory),
			mail.WithSMTPAuth(mail.SMTPAuthAutoDiscover),
			mail.WithUsername(m.User), mail.WithPassword(m.Password))
	}
	c, err := mail.NewClient(host, opts...)
	if err != nil {
		return err
	}
	err = c.DialAndSendWithContext(ctx, msg)
	var refused *mail.SendError
	if errors.As(err, &refused) && refused.ErrorCode() >= 500 {
		return fmt.Errorf("%w: %w", broker.ErrPermanent, err)
	}
	return err
}
