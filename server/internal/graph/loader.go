package graph

import (
	"context"
	"time"

	"github.com/vikstrous/dataloadgen"

	"tiketkampus/internal/dashboard"
)

// Source adalah sumber data dasbor. Implementasinya
// dashboard.Repository; test memakai versi palsu yang menghitung
// panggilan.
type Source interface {
	Events(ctx context.Context, organizerID, limit int) (
		[]dashboard.Event, error)
	TicketTypes(ctx context.Context, eventIDs []int) (
		map[int][]dashboard.TicketType, error)
	Sales(ctx context.Context, typeIDs []int) (
		map[int]dashboard.Sales, error)
}

// internalError menandai kesalahan dari Source. Pesannya tidak pernah
// dikirim ke klien (lihat SetErrorPresenter di handler.go).
type internalError struct{ error }

func (e internalError) Unwrap() error { return e.error }

// batch membungkus fungsi batch milik Source agar kesalahannya
// ditandai internalError.
func batch[V any](f func(context.Context, []int) (map[int]V, error)) func(
	context.Context, []int) (map[int]V, error) {
	return func(ctx context.Context, keys []int) (map[int]V, error) {
		m, err := f(ctx, keys)
		if err != nil {
			return nil, internalError{err}
		}
		return m, nil
	}
}

// Loader DataLoader mengumpulkan semua Load dengan jenis yang sama
// selama 2 ms, lalu memanggil Source sekali untuk seluruh kunci.
// Hasilnya disimpan selama satu request.
type loaderSet struct {
	ticketTypes *dataloadgen.Loader[int, []dashboard.TicketType]
	sales       *dataloadgen.Loader[int, dashboard.Sales]
}

type loaderKey struct{}

// withLoaders membuat loader baru untuk SETIAP request. Loader yang
// dipakai bersama lintas request akan menyajikan data usang dan,
// lebih buruk lagi, data milik pengguna lain dari cache-nya.
func withLoaders(ctx context.Context, src Source) context.Context {
	wait := dataloadgen.WithWait(2 * time.Millisecond)
	return context.WithValue(ctx, loaderKey{}, &loaderSet{
		ticketTypes: dataloadgen.NewMappedLoader(batch(src.TicketTypes),
			wait),
		sales: dataloadgen.NewMappedLoader(batch(src.Sales), wait),
	})
}

func loaders(ctx context.Context) *loaderSet {
	return ctx.Value(loaderKey{}).(*loaderSet)
}
