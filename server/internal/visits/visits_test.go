package visits

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"tiketkampus/internal/db/dbtest"
)

func TestSource(t *testing.T) {
	for from, want := range map[string]string{
		"": "langsung", "instagram": "instagram",
		"l.instagram.com": "instagram", "www.google.co.id": "pencarian",
		"gemini.google.com": "mesin ai", "chatgpt.com": "mesin ai",
		"POSTER": "poster", "situs-rina.example": "lain",
		"mygoogle.example": "lain",
	} {
		if got := Source(from); got != want {
			t.Errorf("Source(%q) = %q, seharusnya %q", from, got, want)
		}
	}
}

func TestAdd(t *testing.T) {
	c := &Counter{}
	for _, p := range []string{"/events/0", "/events/1?nama=rina",
		"/app/account", "/events/9999999999", "x"} {
		c.Add(p, "")
	}
	if len(c.n) != 0 {
		t.Errorf("halaman karangan ikut dihitung: %v", c.n)
	}
	for i := range 3 * maxKeys {
		c.Add(fmt.Sprint("/events/", i+1), "")
	}
	if len(c.n) != maxKeys {
		t.Errorf("%d kunci di memori, batasnya %d", len(c.n), maxKeys)
	}
}

// TestSave: dua server menyimpan bersamaan, tidak ada yang hilang.
func TestSave(t *testing.T) {
	pool := dbtest.New(t)
	var wg sync.WaitGroup
	for range 2 {
		c := &Counter{DB: pool}
		wg.Go(func() {
			for range 20 {
				for id := range 5 {
					c.Add(fmt.Sprint("/events/", id+1), "l.instagram.com")
				}
				if _, err := c.Save(t.Context()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	var rows, total int
	err := pool.QueryRow(t.Context(), `SELECT count(*), sum(views)
		FROM visits WHERE source = 'instagram'`).Scan(&rows, &total)
	if err != nil || rows != 5 || total != 200 {
		t.Errorf("%d baris, %d kunjungan, %v", rows, total, err)
	}
}

func TestReport(t *testing.T) {
	pool := dbtest.New(t)
	_, err := pool.Exec(t.Context(), `
		WITH o AS (INSERT INTO users (email, name, role)
			VALUES ('p@hmif.example', 'HMIF', 'organizer') RETURNING id),
		e AS (INSERT INTO events (id, organizer_id, title, venue,
				starts_at, description, category)
			OVERRIDING SYSTEM VALUE
			SELECT 7, id, 'Konser', 'Aula', now() + interval '9 days', '',
				'Konser' FROM o RETURNING id),
		t AS (INSERT INTO ticket_types (event_id, name, price, quota)
			SELECT id, 'Umum', 1000, 10 FROM e RETURNING id)
		INSERT INTO orders (user_id, ticket_type_id, quantity, unit_price,
			status) SELECT o.id, t.id, 1, 1000, s::text FROM o, t,
			unnest(ARRAY['paid', 'expired']) s`)
	if err != nil {
		t.Fatal(err)
	}
	c := &Counter{DB: pool}
	for i, p := range []string{"/", "/events/7", "/events/7",
		"/app/events/7"} {
		c.Add(p, []string{"", "whatsapp"}[i%2])
	}
	if _, err = c.Save(t.Context()); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	err = Report(t.Context(), pool, &out, time.Now().AddDate(0, 0, -7))
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(out.String())
	if got := strings.Join(fields, " "); got != "ACARA DILIHAT DIBUKA "+
		"DIPESAN LUNAS Konser 2 1 2 1 ASAL DILIHAT langsung 2 "+
		"whatsapp 1" {
		t.Errorf("laporan:\n%s", out.String())
	}
}
