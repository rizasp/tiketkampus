package gate

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/pass"
)

const (
	codeA = "TK-AAAAAAAAAAAA" // lunas
	codeB = "TK-BBBBBBBBBBBB" // lunas
	codeC = "TK-CCCCCCCCCCCC" // dibatalkan
	hmif  = 1                 // panitia di data contoh
)

var night = time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

func setup(t *testing.T) *Service {
	t.Helper()
	key, err := pass.NewSigner(base64.StdEncoding.EncodeToString(
		make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{DB: dbtest.New(t), Key: key}
	if err := db.Seed(t.Context(), s.DB); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{`INSERT INTO orders (user_id,
			ticket_type_id, quantity, unit_price, status) VALUES
			(4, 3, 2, 75000, 'paid'), (4, 3, 1, 0, 'cancelled')`,
		`INSERT INTO tickets (order_id, code) VALUES (1, '` + codeA +
			`'), (1, '` + codeB + `'), (2, '` + codeC + `')`} {
		if _, err := s.DB.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func (s *Service) qr(eventID int, code string) string {
	return s.Key.Sign(pass.Ticket{EventID: eventID, TypeID: 3, Code: code})
}

func id(last string) string {
	return "00000000-0000-4000-8000-" + strings.Repeat("0",
		12-len(last)) + last
}

func TestRecord(t *testing.T) {
	s := setup(t)
	scans := []Scan{
		{id("1"), s.qr(2, codeA), night},
		{id("2"), codeB, night}, // diketik petugas
		{id("3"), s.qr(2, codeA), night.Add(time.Minute)},
		{id("4"), s.qr(2, codeC), night},
		{id("5"), s.qr(1, codeA), night}, // ditandatangani untuk acara lain
		{id("6"), s.qr(2, codeA)[:60], night},
		{id("7"), s.qr(2, "TK-DDDDDDDDDDDD"), night}, // tidak ada
		{id("1"), codeB, night},                      // ID yang dipakai lagi
	}
	first := &pass.Entry{Code: codeA, Gate: "Utara", At: night}
	want := []Outcome{
		{id("1"), Accepted, codeA, nil},
		{id("2"), Accepted, codeB, nil},
		{id("3"), Duplicate, codeA, first},
		{id("4"), Revoked, codeC, nil},
		{ID: id("5"), Result: Unknown},
		{ID: id("6"), Result: Unknown},
		{ID: id("7"), Result: Unknown},
	}
	for round := range 2 { // kiriman yang jawabannya hilang di jalan
		got, err := s.Record(t.Context(), 2, hmif, "Utara", scans[:7])
		if err != nil {
			t.Fatal(err)
		}
		for i := range got {
			if got[i].First != nil {
				got[i].First.At = got[i].First.At.UTC()
			}
			if !reflect.DeepEqual(got[i], want[i]) {
				t.Errorf("kiriman %d, %d: %+v, seharusnya %+v", round, i,
					got[i], want[i])
			}
		}
	}
	got, err := s.Record(t.Context(), 2, hmif, "Utara", scans[7:])
	if err != nil || got[0].Result != Duplicate {
		t.Errorf("ID dipakai lagi: %+v, %v", got, err)
	}
	var rows int
	err = s.DB.QueryRow(t.Context(), `SELECT count(*) FROM check_ins`).
		Scan(&rows)
	if err != nil || rows != 3 {
		t.Errorf("%d baris, %v; seharusnya 3 termasuk yang kembar", rows,
			err)
	}
}

// TestTwoDoors: tiket yang sama dikirim delapan ponsel pada saat
// bersamaan. Tepat satu yang diterima.
func TestTwoDoors(t *testing.T) {
	s := setup(t)
	var wg sync.WaitGroup
	var accepted atomic.Int32
	for i := range 8 {
		wg.Go(func() {
			got, err := s.Record(t.Context(), 2, hmif, "Pintu",
				[]Scan{{id(strconv.Itoa(i)), codeA, night}})
			if err != nil {
				t.Error(err)
			} else if got[0].Result == Accepted {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if n := accepted.Load(); n != 1 {
		t.Errorf("diterima %d kali", n)
	}
}

func TestDoor(t *testing.T) {
	s := setup(t)
	_, err := s.Record(t.Context(), 2, hmif, "Utara",
		[]Scan{{id("1"), codeA, night}, {id("2"), codeA, night}})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.Door(t.Context(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if d.Event.Title != "Konser Amal Himpunan" || d.Issued != 2 ||
		len(d.TicketTypes) != 2 || len(d.Entered) != 1 ||
		!reflect.DeepEqual(d.Revoked, []string{codeC}) {
		t.Errorf("pintu = %+v", d)
	}

	// Jawaban ini langsung dibaca program di ponsel.
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "rina") {
		t.Errorf("data pembeli ikut terkirim: %s", raw)
	}
	var phone pass.Door
	if err := json.Unmarshal(raw, &phone); err != nil {
		t.Fatal(err)
	}
	for code, want := range map[string]pass.Verdict{codeA: pass.Used,
		codeB: pass.Welcome, codeC: pass.Revoked,
		"TK-DDDDDDDDDDDD": pass.Welcome} { // dijual sesudah bekal diunduh
		if got := phone.Check(s.qr(2, code)).Verdict; got != want {
			t.Errorf("%s: %s, seharusnya %s", code, got, want)
		}
	}
}
