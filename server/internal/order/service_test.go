package order

import (
	"context"
	"testing"
	"time"
)

// stubRepo menghitung panggilan Place tanpa basis data.
type stubRepo struct{ calls int }

func (s *stubRepo) TicketTypes(context.Context, int) ([]TicketType,
	error) {
	return nil, nil
}

func (s *stubRepo) Place(_ context.Context, _ int, in PlaceInput,
	_ string, _ time.Time) (Order, error) {
	s.calls++
	return Order{Quantity: in.Quantity}, nil
}

func (s *stubRepo) ByUser(context.Context, int, int, int) ([]Order,
	error) {
	return nil, nil
}

func (s *stubRepo) Get(context.Context, int, int) (Order, error) {
	return Order{}, nil
}

func (s *stubRepo) Cancel(context.Context, int, int) error { return nil }

func (s *stubRepo) Extend(context.Context, int, int) (Order, error) {
	return Order{}, nil
}

func (s *stubRepo) Queued(context.Context, int) (bool, error) {
	return false, nil
}

func (s *stubRepo) Enqueue(context.Context, int, PlaceInput,
	string) (Request, error) {
	return Request{}, nil
}

func (s *stubRepo) Request(context.Context, string, int) (Request,
	error) {
	return Request{}, nil
}

func TestSellable(t *testing.T) {
	now := time.Date(2027, 2, 1, 19, 0, 0, 0, time.UTC)
	later := now.Add(time.Hour)
	tests := []struct {
		name                 string
		starts               time.Time
		left, held, quantity int
		want                 error
	}{
		{"masih banyak", later, 120, 0, 2, nil},
		{"tepat habis", later, 2, 0, 2, nil},
		{"kurang satu", later, 1, 0, 2, ErrSoldOut},
		{"sudah habis", later, 0, 0, 1, ErrSoldOut},
		{"satu detik lagi mulai", now.Add(time.Second), 9, 0, 1, nil},
		{"tepat saat mulai", now, 9, 0, 1, ErrSalesClosed},
		{"sudah lewat", now.Add(-time.Hour), 9, 0, 1, ErrSalesClosed},
		{"lewat dan habis", now, 0, 0, 1, ErrSalesClosed},
		{"menggenapi jatah", later, 120, 3, 1, nil},
		{"melebihi jatah", later, 120, 3, 2, ErrPersonLimit},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := sellable(tc.starts, now, tc.left, tc.held,
				tc.quantity)
			if got != tc.want {
				t.Errorf("sellable = %v, seharusnya %v", got, tc.want)
			}
		})
	}
}

// Angkanya ditulis langsung. Dengan MaxPerOrder, test ini akan ikut
// berubah bila konstantanya salah, dan kesalahan itu tidak terlihat.
func TestValidate(t *testing.T) {
	for q, ok := range map[int]bool{-1: false, 0: false, 1: true,
		4: true, 5: false} {
		err := validate(PlaceInput{TicketTypeID: 1, Quantity: q})
		if (err == nil) != ok {
			t.Errorf("%d tiket: %v", q, err)
		}
	}
}

func TestPlaceValidation(t *testing.T) {
	repo := &stubRepo{}
	svc := NewService(repo, time.Now)
	_, err := svc.Place(context.Background(), 1, PlaceInput{
		TicketTypeID: 0, Quantity: 9}, "")
	verr, ok := err.(ValidationError)
	if !ok || len(verr) != 2 || repo.calls != 0 {
		t.Fatalf("err = %v (%d field), repo dipanggil %d kali",
			err, len(verr), repo.calls)
	}
	_, err = svc.Place(context.Background(), 1, PlaceInput{
		TicketTypeID: 1, Quantity: 2}, "")
	if err != nil || repo.calls != 1 {
		t.Errorf("masukan valid ditolak: %v", err)
	}
}
