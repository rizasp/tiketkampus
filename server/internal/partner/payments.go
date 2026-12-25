// Package partner adalah perbatasan aplikasi utama dengan dua layanan
// lain: yang kita minta dari pembayaran, dan yang boleh ditanyakan
// notifikasi. Bentuk datanya dijaga contoh di server/kontrak/.
package partner

import (
	"context"

	"tiketkampus/internal/service"
)

// Payments memenuhi web.PaymentPage.
type Payments struct{ client service.Client }

func NewPayments(base, token string) *Payments {
	return &Payments{service.Client{Base: base, Token: token}}
}

type charge struct {
	OrderID int    `json:"order_id"`
	Amount  int    `json:"amount"`
	Back    string `json:"back"`
}

type page struct {
	URL string `json:"url"`
}

// Page meminta alamat halaman bayar untuk satu pesanan.
func (p *Payments) Page(ctx context.Context, orderID, amount int,
	back string) (string, error) {
	var out page
	err := p.client.Do(ctx, "POST", "/v1/charges",
		charge{orderID, amount, back}, &out)
	return out.URL, err
}
