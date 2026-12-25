package main

import (
	"context"
	"fmt"
	"strings"
)

type orderPaid struct {
	OrderID int `json:"order_id"`
}

// eticket mengirim e-tiket untuk pesanan yang sudah lunas. Aman
// dipanggil berulang: email yang sudah tercatat tidak dikirim lagi.
func (n *notifier) eticket(ctx context.Context, p orderPaid) error {
	return n.once(ctx, fmt.Sprintf("e-tiket-%d", p.OrderID), func() (
		Mail, bool, error) {
		t, ok, err := ask[ticket](ctx, n,
			fmt.Sprintf("/v1/etickets/%d", p.OrderID))
		if err != nil || !ok {
			return Mail{}, false, err
		}
		pdf, err := render(t)
		return Mail{Name: t.Name, To: t.Email,
				Subject: "E-tiket " + t.Event, Text: ticketText(t),
				File: fmt.Sprintf("e-tiket-%d.pdf", t.OrderID), PDF: pdf},
			err == nil, err
	})
}

func ticketText(t ticket) string {
	return fmt.Sprintf(`Halo %s,

Pesanan #%d sudah lunas. E-tiketnya terlampir sebagai PDF.

%s
%s
%s
%d tiket %s

Tiket yang sama dapat dibuka di %s, juga
tanpa jaringan. Jangan bagikan kode tiket kepada orang lain.
`, t.Name, t.OrderID, t.Event, when(t.StartsAt), t.Venue, len(t.Codes),
		t.Type, t.URL)
}

type newsletterDue struct {
	ConsentID string `json:"consent_id"`
	Issue     string `json:"issue"` // mis. kabar-2026-52
}

// newsletter mengirim satu edisi kabar acara kepada satu orang.
func (n *notifier) newsletter(ctx context.Context,
	d newsletterDue) error {
	return n.once(ctx, d.Issue+"-"+d.ConsentID, func() (Mail, bool,
		error) {
		v, ok, err := ask[newsletter](ctx, n,
			"/v1/newsletters/"+d.ConsentID)
		if err != nil || !ok || len(v.Events) == 0 {
			return Mail{}, false, err
		}
		return Mail{Name: v.Name, To: v.Email,
			Subject: "Acara kampus dua minggu ke depan",
			Text: "Halo " + v.Name + ",\n\n" +
				strings.Join(v.Events, "\n\n") +
				"\n\nEmail ini dikirim karena kamu memintanya di akunmu." +
				"\nBerhenti menerima: " + v.Unsubscribe + "\n",
			Unsubscribe: v.Unsubscribe}, true, nil
	})
}
