package graph

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/99designs/gqlgen/graphql"
	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/vektah/gqlparser/v2/gqlerror"
)

// MaxComplexity adalah biaya terbesar satu operasi. Biaya dihitung
// sebelum resolver mana pun berjalan (lihat complexity di bawah).
const MaxComplexity = 2000

// MaxTicketTypes adalah asumsi di balik biaya: satu acara punya paling
// banyak 10 jenis tiket. Batas ini harus ditegakkan saat jenis tiket
// dibuat (Tugas 10.18); tanpa itu, perkiraan biaya di bawah meleset.
const MaxTicketTypes = 10

// NewHandler membuat endpoint GraphQL dasbor. Di produksi,
// introspeksi dimatikan agar skema lengkap tidak dibagikan ke semua
// orang; dokumentasinya ada di schema.graphqls.
func NewHandler(src Source, production bool,
	log *slog.Logger) http.Handler {
	cfg := Config{Resolvers: &Resolver{src: src}}
	// myEvents(first: n) mengembalikan sampai n acara; setiap acara
	// punya paling banyak MaxTicketTypes jenis tiket.
	cfg.Complexity.Query.MyEvents = func(child, first int) int {
		return first * child
	}
	cfg.Complexity.Event.TicketTypes = func(child int) int {
		return MaxTicketTypes * child
	}
	srv := handler.New(NewExecutableSchema(cfg))
	srv.AddTransport(transport.POST{}) // tanpa GET: tidak ada CSRF lewat URL
	srv.Use(extension.FixedComplexityLimit(MaxComplexity))
	if !production {
		srv.Use(extension.Introspection{})
	}
	// Kesalahan dari sumber data (mis. basis data) dicatat di log dan
	// diganti pesan umum agar detail internal tidak bocor ke klien.
	srv.SetErrorPresenter(func(ctx context.Context,
		err error) *gqlerror.Error {
		var ie internalError
		if !errors.As(err, &ie) {
			return graphql.DefaultErrorPresenter(ctx, err)
		}
		log.Error("graphql", "err", err)
		return gqlerror.ErrorPathf(graphql.GetPath(ctx),
			"terjadi kesalahan di server")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.ServeHTTP(w, r.WithContext(withLoaders(r.Context(), src)))
	})
}
