package graph

import (
	"context"

	"github.com/vektah/gqlparser/v2/gqlerror"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/dashboard"
)

// Resolver adalah akar semua resolver. Setiap resolver hanya
// mengambil data lewat loader per request, tidak pernah per baris.
type Resolver struct {
	src Source
}

type (
	queryResolver      struct{ *Resolver }
	eventResolver      struct{ *Resolver }
	ticketTypeResolver struct{ *Resolver }
)

func (r *Resolver) Query() QueryResolver { return &queryResolver{r} }
func (r *Resolver) Event() EventResolver { return &eventResolver{r} }
func (r *Resolver) TicketType() TicketTypeResolver {
	return &ticketTypeResolver{r}
}

// MyEvents adalah satu-satunya pintu masuk ke data. Pemeriksaan hak
// ada di sini: penyelenggara hanya melihat acaranya sendiri, dan
// semua field di bawahnya berasal dari acara yang sudah lolos.
func (r *queryResolver) MyEvents(ctx context.Context,
	first int) ([]dashboard.Event, error) {
	if first < 1 || first > 50 {
		return nil, gqlerror.Errorf("first harus 1 sampai 50")
	}
	u, ok := auth.UserFrom(ctx)
	if !ok {
		return nil, gqlerror.Errorf("belum masuk")
	}
	organizer := u.ID
	if u.Role == auth.Admin {
		organizer = 0 // semua acara
	}
	events, err := r.src.Events(ctx, organizer, first)
	if err != nil {
		return nil, internalError{err}
	}
	return events, nil
}

func (r *eventResolver) TicketTypes(ctx context.Context,
	obj *dashboard.Event) ([]dashboard.TicketType, error) {
	return loaders(ctx).ticketTypes.Load(ctx, obj.ID)
}

// Revenue menjumlahkan pendapatan semua jenis tiket acara. Loader yang
// sama dipakai ulang, jadi tidak ada query tambahan.
func (r *eventResolver) Revenue(ctx context.Context,
	obj *dashboard.Event) (int, error) {
	l := loaders(ctx)
	types, err := l.ticketTypes.Load(ctx, obj.ID)
	if err != nil {
		return 0, err
	}
	ids := make([]int, len(types))
	for i, t := range types {
		ids[i] = t.ID
	}
	sales, err := l.sales.LoadAll(ctx, ids)
	total := 0
	for _, s := range sales {
		total += s.Revenue
	}
	return total, err
}

func (r *ticketTypeResolver) Sales(ctx context.Context,
	obj *dashboard.TicketType) (dashboard.Sales, error) {
	return loaders(ctx).sales.Load(ctx, obj.ID)
}
