package web

import (
	"context"
	"strings"
	"testing"

	"tiketkampus/internal/gate"
	"tiketkampus/internal/order"
	"tiketkampus/internal/pass"
)

// fakeGate: aturannya diuji di paket gate; di sini hanya lapisan HTTP.
type fakeGate struct{}

func (fakeGate) Door(_ context.Context, id int) (gate.Door, error) {
	return gate.Door{Event: order.EventInfo{ID: id, Title: "Seminar"},
		PublicKeys:  [][]byte{make([]byte, 32)},
		TicketTypes: []gate.TicketType{{ID: 1, Name: "Umum"}},
		Revoked:     []string{}, Entered: []pass.Entry{}}, nil
}

func (fakeGate) Record(_ context.Context, _, _ int, _ string,
	scans []gate.Scan) ([]gate.Outcome, error) {
	list := make([]gate.Outcome, len(scans))
	for i, s := range scans {
		list[i] = gate.Outcome{ID: s.ID, Result: gate.Accepted}
	}
	return list, nil
}

func TestGate(t *testing.T) {
	h := newTestApp(t)
	hmif := login(t, h, "panitia@hmif.example")
	rec := do(h, "GET", "/api/v1/events/1/gate", "", hmif)
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("bekal: %d %v", rec.Code, rec.Header())
	}
	const id = "00000000-0000-4000-8000-000000000001"
	scan := func(id, ticket, at string) string {
		return `{"id":"` + id + `","ticket":"` + ticket + `","at":"` + at +
			`"}`
	}
	const at = "2027-01-15T02:00:00Z"
	good := scan(id, "TK-AAAAAAAAAAAA", at)
	for name, tc := range map[string]struct {
		gate, scans string
		want        int
	}{
		"satu":         {"Utara", good, 200},
		"tanpa nama":   {" ", good, 422},
		"tanpa isi":    {"Utara", "", 422},
		"terlalu baur": {"Utara", strings.Repeat(good+",", 100) + good, 422},
		"id aneh":      {"Utara", scan("1", "TK-A", at), 422},
		"tiket panjang": {"Utara", scan(id, strings.Repeat("A", 201), at),
			422},
		"jam rusak": {"Utara", scan(id, "TK-A", "tadi"), 400},
	} {
		body := `{"gate":"` + tc.gate + `","check_ins":[` + tc.scans + `]}`
		rec := do(h, "POST", "/api/v1/events/1/check-ins", body, hmif)
		if rec.Code != tc.want {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
