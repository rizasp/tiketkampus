package order

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiketkampus/internal/outbox"
)

type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) TicketTypes(ctx context.Context,
	eventID int) ([]TicketType, error) {
	rows, _ := r.db.Query(ctx, `SELECT id, name, price, quota - sold
		FROM ticket_types WHERE event_id = $1 ORDER BY price, id`,
		eventID)
	return pgx.CollectRows(rows, pgx.RowToStructByPos[TicketType])
}

// Place membuat pesanan. Dengan Idempotency-Key, request ulang dari
// klien yang tidak sempat menerima respons mendapat pesanan yang
// sama, bukan pesanan kedua.
func (r *PostgresRepository) Place(ctx context.Context, userID int,
	in PlaceInput, key string, now time.Time) (Order, error) {
	hash := requestHash(in)
	if key != "" {
		// Jalur cepat: pesanan dengan kunci ini sudah tersimpan.
		o, err := r.byKey(ctx, userID, key, hash)
		if !errors.Is(err, pgx.ErrNoRows) {
			return o, err
		}
	}
	o, err := r.place(ctx, userID, in, key, hash, now)
	if err != nil && key != "" {
		// Mungkin request kembar yang berjalan bersamaan sudah lebih
		// dulu tersimpan, bahkan mengambil tiket terakhir. Transaksi kita
		// dibatalkan seluruhnya; kembalikan pesanan pemenangnya.
		twin, err := r.byKey(ctx, userID, key, hash)
		if !errors.Is(err, pgx.ErrNoRows) {
			return twin, err
		}
	}
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &pgErr) &&
		pgErr.ConstraintName == "ticket_types_check":
		// Lapis kedua: CHECK sold <= quota menolak penjualan berlebih
		// seandainya penguncian di place suatu hari terhapus.
		return Order{}, ErrSoldOut
	case err != nil:
		return Order{}, err
	}
	return o, nil
}

// place mengunci sesedikit dan sesingkat mungkin. Baris jenis tiket
// diperebutkan semua pembeli, jadi baru disentuh di langkah terakhir,
// dan kuncinya hanya dipegang selama commit (Subbab 21.8).
func (r *PostgresRepository) place(ctx context.Context, userID int,
	in PlaceInput, key string, hash []byte, now time.Time) (Order, error) {
	o := Order{TicketTypeID: in.TicketTypeID, Quantity: in.Quantity}
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// 1. Kunci pembelinya, lalu hitung tiket yang sudah dipegangnya:
		//    dua pesanan bersamaan dari satu orang tetap bergantian,
		//    sedangkan orang lain tidak perlu menunggu.
		var left, held int
		var expires time.Time
		b := &pgx.Batch{} // dua pernyataan, satu perjalanan
		b.Queue(`SELECT FROM users WHERE id = $1 FOR NO KEY UPDATE`,
			userID)
		b.Queue(`SELECT t.price, t.quota - t.sold, t.name, e.id, e.title,
			e.venue, e.starts_at, (SELECT coalesce(sum(quantity), 0)
				FROM orders WHERE user_id = $2 AND ticket_type_id = t.id
				AND status IN ('pending', 'paid'))
			FROM ticket_types t JOIN events e ON e.id = t.event_id
			WHERE t.id = $1`, in.TicketTypeID, userID).
			QueryRow(func(row pgx.Row) error {
				return row.Scan(&o.UnitPrice, &left, &o.TicketType,
					&o.Event.ID, &o.Event.Title, &o.Event.Venue,
					&o.Event.StartsAt, &held)
			})
		err := tx.SendBatch(ctx, b).Close()
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrTicketTypeNotFound
		case err != nil:
			return err
		}
		// Sisa kuota ini dibaca tanpa kunci. Bila sudah habis, pembeli
		// langsung dijawab tanpa ikut antre.
		if err := sellable(o.Event.StartsAt, now, left, held,
			in.Quantity); err != nil {
			return err
		}

		// 2. Catat pesanannya.
		err = tx.QueryRow(ctx, `INSERT INTO orders (user_id,
			ticket_type_id, quantity, unit_price, idempotency_key,
			request_hash, expires_at)
			VALUES ($1, $2, $3, $4, nullif($5, ''), $6, now() + $7)
			RETURNING id, status, created_at, expires_at`, userID,
			in.TicketTypeID, in.Quantity, o.UnitPrice, key, hash, Window).
			Scan(&o.ID, &o.Status, &o.CreatedAt, &expires)
		if err != nil {
			return err
		}
		if o.UnitPrice > 0 {
			o.Tickets = []string{}
			o.Deadline = Deadline{ExpiresAt: expires,
				ExpiresIn: int(Window.Seconds()), CanExtend: true}
		} else { // tiket gratis tidak menunggu pembayaran
			o.Status = "paid"
			o.Tickets, err = settle(ctx, tx, o.ID, o.Quantity)
			if err != nil {
				return err
			}
		}

		// 3. Ambil kursinya. Syaratnya diperiksa PostgreSQL sesudah
		//    kunci didapat, jadi angka di langkah 1 boleh sudah usang.
		tag, err := tx.Exec(ctx, `UPDATE ticket_types
			SET sold = sold + $2 WHERE id = $1 AND quota - sold >= $2`,
			in.TicketTypeID, in.Quantity)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrSoldOut // langkah 2 ikut dibatalkan
		}
		return err
	})
	o.Total = o.UnitPrice * o.Quantity
	return o, err
}

// settle melunasi pesanan yang barisnya sudah dikunci: status, e-tiket,
// dan kabar "order.paid" tersimpan bersama atau tidak sama sekali.
func settle(ctx context.Context, tx pgx.Tx, orderID,
	quantity int) ([]string, error) {
	codes := make([]string, quantity)
	for i := range codes {
		codes[i] = "TK-" + rand.Text()[:12]
	}
	_, err := tx.Exec(ctx, `UPDATE orders SET status = 'paid'
		WHERE id = $1`, orderID)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO tickets (order_id, code)
		SELECT $1, unnest($2::text[])`, orderID, codes)
	if err != nil {
		return nil, err
	}
	return codes, outbox.Add(ctx, tx, "order.paid", Paid{OrderID: orderID})
}

// orderSelect dipakai bersama oleh byKey, ByUser, dan Get; urutan
// kolomnya sama dengan scanOrder.
const orderSelect = `SELECT o.id, e.id, e.title, e.venue, e.starts_at,
	tt.id, tt.name, o.quantity, o.unit_price, o.quantity * o.unit_price,
	o.status, o.created_at, o.request_hash,
	coalesce((SELECT array_agg(t.code ORDER BY t.id) FROM tickets t
		WHERE t.order_id = o.id), '{}'),
	o.expires_at,
	greatest(0, extract(epoch FROM o.expires_at - now()))::int,
	o.extensions < 10
	FROM orders o
	JOIN ticket_types tt ON tt.id = o.ticket_type_id
	JOIN events e ON e.id = tt.event_id `

type storedOrder struct {
	Order
	hash []byte // sidik isi request yang membuatnya
}

func scanOrder(row pgx.CollectableRow) (storedOrder, error) {
	var o storedOrder
	var d Deadline
	err := row.Scan(&o.ID, &o.Event.ID, &o.Event.Title, &o.Event.Venue,
		&o.Event.StartsAt, &o.TicketTypeID, &o.TicketType, &o.Quantity,
		&o.UnitPrice, &o.Total, &o.Status, &o.CreatedAt, &o.hash,
		&o.Tickets, &d.ExpiresAt, &d.ExpiresIn, &d.CanExtend)
	if o.Status == "pending" {
		o.Deadline = d
	}
	return o, err
}

// byKey mencari pesanan milik userID dengan Idempotency-Key key.
// Hasilnya pgx.ErrNoRows bila belum ada, atau ErrKeyReused bila kunci
// itu dulu dipakai untuk isi request yang berbeda.
func (r *PostgresRepository) byKey(ctx context.Context, userID int,
	key string, hash []byte) (Order, error) {
	rows, _ := r.db.Query(ctx, orderSelect+`WHERE o.user_id = $1
		AND o.idempotency_key = $2`, userID, key)
	o, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	switch {
	case err != nil:
		return Order{}, err
	case !bytes.Equal(o.hash, hash):
		return Order{}, ErrKeyReused
	}
	o.Replayed = true
	return o.Order, nil
}

// ByUser mengembalikan pesanan seorang pengguna beserta kode e-tiket.
// Paging keyset memakai ID pesanan: ID selalu naik, jadi "ID < before"
// melanjutkan daftar tepat setelah pesanan terakhir halaman sebelumnya.
func (r *PostgresRepository) ByUser(ctx context.Context, userID, before,
	limit int) ([]Order, error) {
	if before <= 0 {
		before = math.MaxInt64
	}
	rows, _ := r.db.Query(ctx, orderSelect+`WHERE o.user_id = $1
		AND o.id < $2 ORDER BY o.id DESC LIMIT $3`, userID, before, limit)
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Order,
		error) {
		o, err := scanOrder(row)
		return o.Order, err
	})
}

// Get memakai pemilik pesanan sebagai syarat query, bukan sebagai
// pemeriksaan setelah pesanan dibaca (pencegahan BOLA, Subbab 10.5).
func (r *PostgresRepository) Get(ctx context.Context, orderID,
	userID int) (Order, error) {
	rows, _ := r.db.Query(ctx, orderSelect+`WHERE o.id = $1
		AND o.user_id = $2`, orderID, userID)
	o, err := pgx.CollectExactlyOneRow(rows, scanOrder)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrOrderNotFound
	}
	return o.Order, err
}

// Cancel membatalkan pesanan yang belum dibayar dan mengembalikan
// kuotanya dalam satu pernyataan. Syarat user_id memastikan pengguna
// hanya dapat membatalkan pesanannya sendiri; syarat status membuat
// pemanggilan kedua tidak mengembalikan kuota dua kali.
func (r *PostgresRepository) Cancel(ctx context.Context,
	orderID, userID int) error {
	tag, err := r.db.Exec(ctx, `WITH c AS (
			UPDATE orders SET status = 'cancelled'
			WHERE id = $1 AND user_id = $2 AND (status = 'pending'
				OR status = 'paid' AND unit_price = 0)
			RETURNING ticket_type_id, quantity)
		UPDATE ticket_types t SET sold = t.sold - c.quantity
		FROM c WHERE t.id = c.ticket_type_id`, orderID, userID)
	if err != nil || tag.RowsAffected() == 1 {
		return err
	}
	return r.unchanged(ctx, orderID, userID, ErrNotCancellable)
}

// unchanged menjelaskan perubahan yang tidak mengenai satu baris pun:
// bukan milik userID atau tidak ada (404), atau statusnya sudah
// berbeda, yaitu reason (409).
func (r *PostgresRepository) unchanged(ctx context.Context, orderID,
	userID int, reason error) error {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM orders
		WHERE id = $1 AND user_id = $2)`, orderID, userID).Scan(&exists)
	switch {
	case err != nil:
		return err
	case !exists:
		return ErrOrderNotFound
	}
	return reason
}
