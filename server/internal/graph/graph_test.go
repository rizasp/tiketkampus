package graph

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/dashboard"
)

// fakeSource membuat n acara, masing-masing dengan dua jenis tiket,
// dan menghitung berapa kali setiap method dipanggil.
type fakeSource struct {
	n         int
	organizer atomic.Int64
	calls     atomic.Int64
	fail      bool
}

func (f *fakeSource) Events(_ context.Context, organizerID,
	limit int) ([]dashboard.Event, error) {
	f.calls.Add(1)
	f.organizer.Store(int64(organizerID))
	var out []dashboard.Event
	for i := 1; i <= min(f.n, limit); i++ {
		out = append(out, dashboard.Event{ID: i, Title: "Acara",
			StartsAt: time.Date(2027, 1, i, 9, 0, 0, 0, time.UTC)})
	}
	return out, nil
}

func (f *fakeSource) TicketTypes(_ context.Context,
	ids []int) (map[int][]dashboard.TicketType, error) {
	f.calls.Add(1)
	out := map[int][]dashboard.TicketType{}
	for _, id := range ids {
		out[id] = []dashboard.TicketType{
			{ID: id * 10, EventID: id, Price: 50000},
			{ID: id*10 + 1, EventID: id, Price: 25000}}
	}
	return out, nil
}

func (f *fakeSource) Sales(_ context.Context,
	ids []int) (map[int]dashboard.Sales, error) {
	f.calls.Add(1)
	if f.fail {
		return nil, errors.New("pq: koneksi ke 10.0.0.5 terputus")
	}
	out := map[int]dashboard.Sales{}
	for _, id := range ids {
		out[id] = dashboard.Sales{TicketTypeID: id, PaidTickets: 2,
			Revenue: 2 * 1000}
	}
	return out, nil
}

// query menjalankan satu operasi sebagai pengguna u.
func query(t *testing.T, src Source, u auth.User, q string) map[string]any {
	t.Helper()
	h := NewHandler(src, true, slog.New(slog.NewTextHandler(io.Discard,
		nil)))
	body, _ := json.Marshal(map[string]string{"query": q})
	req := httptest.NewRequest("POST", "/", strings.NewReader(
		string(body)))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUser(req.Context(), u))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.NewDecoder(rec.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

const dashboardQuery = `{ myEvents(first: 20) { title revenue
	ticketTypes { name sold sales { paidTickets revenue } } } }`

var organizer = auth.User{ID: 2, Role: auth.Organizer}

// TestNoNPlusOne: berapa pun jumlah acara, satu operasi dasbor hanya
// memanggil sumber data tiga kali (acara, jenis tiket, penjualan).
//
// DataLoader menunggu 2 ms menurut jam. Di laptop yang sibuk, sebagian
// resolver bisa terlambat sehingga batch terpecah. Karena itu test
// berjalan di dalam synctest: jamnya semu dan baru maju setelah semua
// goroutine menunggu, jadi tidak ada resolver yang tertinggal.
func TestNoNPlusOne(t *testing.T) {
	for _, n := range []int{1, 5, 20} {
		synctest.Test(t, func(t *testing.T) {
			src := &fakeSource{n: n}
			out := query(t, src, organizer, dashboardQuery)
			events := out["data"].(map[string]any)["myEvents"].([]any)
			if len(events) != n || src.calls.Load() != 3 {
				t.Errorf("%d acara: %d hasil, %d panggilan; seharusnya 3",
					n, len(events), src.calls.Load())
			}
			first := events[0].(map[string]any)
			if first["revenue"] != 4000.0 {
				t.Errorf("revenue = %v, seharusnya 4000", first["revenue"])
			}
		})
	}
}

func TestOrganizerSeesOwnEventsOnly(t *testing.T) {
	src := &fakeSource{n: 1}
	query(t, src, organizer, `{ myEvents { id } }`)
	if src.organizer.Load() != 2 {
		t.Errorf("penyelenggara 2 meminta acara milik %d",
			src.organizer.Load())
	}
	query(t, src, auth.User{ID: 3, Role: auth.Admin}, `{ myEvents { id } }`)
	if src.organizer.Load() != 0 {
		t.Errorf("admin seharusnya melihat semua acara")
	}
}

func TestLimits(t *testing.T) {
	tests := map[string]string{
		// 50 x (1 + 10 x (1 + 1 + 1 + 3)) = 3050 > 2000
		`{ myEvents(first: 50) { title ticketTypes { name sold
			sales { paidTickets pendingTickets revenue } } } }`: "complexity",
		`{ myEvents(first: 500) { id } }`:      "first harus 1 sampai 50",
		`{ __schema { types { name } } }`:      "introspection",
		`{ myEvents { id organizer { id } } }`: "Cannot query field",
	}
	for q, want := range tests {
		src := &fakeSource{n: 1}
		out := query(t, src, organizer, q)
		msg, _ := json.Marshal(out["errors"])
		if !strings.Contains(string(msg), want) {
			t.Errorf("%s:\n%s\nseharusnya memuat %q", q, msg, want)
		}
	}
}

// TestInternalErrorHidden: pesan kesalahan basis data tidak bocor.
func TestInternalErrorHidden(t *testing.T) {
	out := query(t, &fakeSource{n: 1, fail: true}, organizer,
		`{ myEvents { title revenue } }`)
	msg, _ := json.Marshal(out)
	if strings.Contains(string(msg), "10.0.0.5") ||
		!strings.Contains(string(msg), "terjadi kesalahan di server") {
		t.Errorf("respons = %s", msg)
	}
}
