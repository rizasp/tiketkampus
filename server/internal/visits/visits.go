// Package visits menghitung kunjungan tanpa mencatat siapa yang
// berkunjung: tidak ada cookie, alamat IP, atau nomor pengunjung. Yang
// tersimpan hanya jumlah per hari, halaman, dan asal.
package visits

import (
	"context"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Batas halaman berbeda per simpanan. Tanpa ini siapa pun dapat mengisi
// memori dengan mengarang alamat.
const maxKeys = 1000

type key struct{ page, source string }

// Counter menumpuk hitungan di memori, lalu menyimpannya sekaligus.
// Ribuan orang yang membuka halaman yang sama saat war tiket akan
// memperebutkan satu baris bila setiap kunjungan langsung ditulis.
type Counter struct {
	DB *pgxpool.Pool
	mu sync.Mutex
	n  map[key]int
}

var page = regexp.MustCompile(`^/$|^/(app/)?events/[1-9][0-9]{0,8}$`)

// Add mencatat satu kunjungan. Halaman di luar pola diabaikan.
func (c *Counter) Add(path, from string) {
	if !page.MatchString(path) {
		return
	}
	k := key{path, Source(from)}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[key]int{}
	}
	if _, ok := c.n[k]; ok || len(c.n) < maxKeys {
		c.n[k]++
	}
}

// Save memindahkan hitungan ke basis data dan mengembalikan jumlah
// barisnya. Bila gagal, hitungannya dikembalikan ke memori.
func (c *Counter) Save(ctx context.Context) (int, error) {
	c.mu.Lock()
	n := c.n
	c.n = nil
	c.mu.Unlock()
	if len(n) == 0 {
		return 0, nil
	}
	var pages, sources []string
	var views []int
	for k, v := range n {
		pages = append(pages, k.page)
		sources = append(sources, k.source)
		views = append(views, v)
	}
	// Diurutkan supaya dua server tidak saling mengunci.
	_, err := c.DB.Exec(ctx, `INSERT INTO visits (day, page, source, views)
		SELECT (now() AT TIME ZONE 'Asia/Jakarta')::date, * FROM
			unnest($1::text[], $2::text[], $3::int[]) v(page, source, n)
		ORDER BY page, source
		ON CONFLICT (day, page, source)
		DO UPDATE SET views = visits.views + excluded.views`,
		pages, sources, views)
	if err != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.n == nil {
			c.n = map[key]int{}
		}
		for k, v := range n {
			c.n[k] += v
		}
	}
	return len(n), err
}

// sources mengelompokkan asal. Alamat lengkapnya tidak disimpan: ia
// dapat memuat nama orang atau kata yang sedang dicari.
var sources = map[string]string{
	"google": "pencarian", "bing": "pencarian", "duckduckgo": "pencarian",
	"instagram": "instagram", "whatsapp": "whatsapp", "tiktok": "tiktok",
	"chatgpt": "mesin ai", "claude": "mesin ai", "gemini": "mesin ai",
	"perplexity": "mesin ai", "poster": "poster", "email": "email",
	"situs ini": "situs ini",
}

// Source membaca utm_source atau nama host perujuk.
func Source(from string) string {
	from = strings.ToLower(from)
	if from == "" {
		return "langsung"
	}
	if s, ok := sources[from]; ok {
		return s
	}
	labels := strings.Split(from, ".") // l.instagram.com, www.google.co.id
	for k, s := range maps.All(sources) {
		for _, l := range labels {
			if l == k {
				if k == "google" && labels[0] == "gemini" {
					return "mesin ai"
				}
				return s
			}
		}
	}
	return "lain"
}

// Report mencetak perjalanan dari halaman acara sampai pembayaran.
// Pesanan dihitung dari tabelnya sendiri, bukan dari kunjungan.
func Report(ctx context.Context, db *pgxpool.Pool, w io.Writer,
	since time.Time) error {
	rows, _ := db.Query(ctx, `
		WITH v AS (
			SELECT split_part(replace(page, '/app', ''), '/', 3)::int AS id,
				sum(views) FILTER (WHERE page LIKE '/events/%') AS seen,
				sum(views) FILTER (WHERE page LIKE '/app/%') AS opened
			FROM visits WHERE day >= $1 AND page <> '/' GROUP BY 1),
		o AS (
			SELECT t.event_id AS id, count(*) AS ordered,
				count(*) FILTER (WHERE o.status = 'paid') AS paid
			FROM orders o JOIN ticket_types t ON t.id = o.ticket_type_id
			WHERE o.created_at >= $1 GROUP BY 1)
		SELECT e.title, coalesce(seen, 0), coalesce(opened, 0),
			coalesce(ordered, 0), coalesce(paid, 0)
		FROM events e LEFT JOIN v USING (id) LEFT JOIN o USING (id)
		WHERE v.id IS NOT NULL OR o.id IS NOT NULL
		ORDER BY 2 DESC, e.id`, since)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ACARA\tDILIHAT\tDIBUKA\tDIPESAN\tLUNAS")
	var title string
	var seen, opened, ordered, paid int
	_, err := pgx.ForEachRow(rows, []any{&title, &seen, &opened, &ordered,
		&paid}, func() error {
		fmt.Fprintf(tw, "%s\t%d\t%d\t%d\t%d\n", title, seen, opened,
			ordered, paid)
		return nil
	})
	if err != nil {
		return err
	}
	rows, _ = db.Query(ctx, `SELECT source, sum(views) FROM visits
		WHERE day >= $1 AND page NOT LIKE '/app/%'
		GROUP BY 1 ORDER BY 2 DESC, 1`, since)
	fmt.Fprintln(tw, "\nASAL\tDILIHAT")
	_, err = pgx.ForEachRow(rows, []any{&title, &seen}, func() error {
		fmt.Fprintf(tw, "%s\t%d\n", title, seen)
		return nil
	})
	if err != nil {
		return err
	}
	return tw.Flush()
}
