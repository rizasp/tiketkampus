package stock

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Listen meneruskan NOTIFY dari PostgreSQL ke hub sampai ctx selesai.
// Koneksinya terpisah dari pool karena dipegang selama server hidup.
func Listen(ctx context.Context, pool *pgxpool.Pool, h *Hub) {
	for ctx.Err() == nil {
		err := listen(ctx, pool.Config().ConnConfig, h)
		if ctx.Err() != nil {
			return
		}
		h.log.Warn("LISTEN terputus, dicoba lagi", "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

func listen(ctx context.Context, cfg *pgx.ConnConfig, h *Hub) error {
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(context.WithoutCancel(ctx))
	if _, err := conn.Exec(ctx, "LISTEN ticket_stock"); err != nil {
		return err
	}
	h.ChangedAll()
	for {
		n, err := conn.WaitForNotification(ctx)
		if err != nil {
			return err
		}
		if id, err := strconv.Atoi(n.Payload); err == nil {
			h.Changed(id)
		}
	}
}
