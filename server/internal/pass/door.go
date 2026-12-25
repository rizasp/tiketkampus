package pass

import (
	"errors"
	"slices"
	"time"
)

// Door adalah semua yang diketahui satu pintu. Bentuk JSON-nya sama
// dengan jawaban GET /api/v1/events/{id}/gate, jadi ponsel tinggal
// meneruskannya ke sini.
type Door struct {
	Event struct {
		ID int `json:"id"`
	} `json:"event"`
	PublicKeys [][]byte `json:"public_keys"` // base64 di JSON
	Revoked    []string `json:"revoked"`     // kode yang dibatalkan
	Entered    []Entry  `json:"entered"`     // yang sudah masuk
}

// Entry adalah satu orang yang sudah masuk.
type Entry struct {
	Code string    `json:"code"`
	Gate string    `json:"gate"`
	At   time.Time `json:"at"`
}

// Verdict adalah keputusan di pintu.
type Verdict string

const (
	Welcome    Verdict = "welcome"
	Used       Verdict = "used"        // sudah dipakai masuk
	Revoked    Verdict = "revoked"     // pesanannya dibatalkan
	WrongEvent Verdict = "wrong_event" // asli, untuk acara lain
	Forged     Verdict = "forged"      // tidak ditandatangani server
	Unsigned   Verdict = "unsigned"    // kode saja: tanyakan ke server
	NotTicket  Verdict = "not_ticket"  // QR lain
)

// Result adalah keputusan beserta yang perlu dilihat petugas.
type Result struct {
	Verdict Verdict `json:"verdict"`
	Code    string  `json:"code,omitempty"`
	TypeID  int     `json:"ticket_type_id,omitempty"`
	First   *Entry  `json:"first,omitempty"` // bila sudah dipakai
}

// Check memutuskan apakah pemegang QR ini boleh masuk. Urutannya
// penting: yang palsu tidak pernah dijawab dengan rincian tiketnya.
func (d *Door) Check(qr string) Result {
	t, err := Open(qr, d.PublicKeys)
	switch {
	case errors.Is(err, ErrFormat):
		if code := Code(qr); code != "" {
			return Result{Verdict: Unsigned, Code: code}
		}
		return Result{Verdict: NotTicket}
	case err != nil:
		return Result{Verdict: Forged}
	}
	r := Result{Code: t.Code, TypeID: t.TypeID}
	seen := slices.IndexFunc(d.Entered,
		func(e Entry) bool { return e.Code == t.Code })
	switch {
	case t.EventID != d.Event.ID:
		r.Verdict = WrongEvent
	case slices.Contains(d.Revoked, t.Code):
		r.Verdict = Revoked
	case seen >= 0:
		r.Verdict, r.First = Used, &d.Entered[seen]
	default:
		r.Verdict = Welcome
	}
	return r
}

// Admit adalah Check yang mengingat: tiket yang baru saja masuk ditolak
// pada pemeriksaan berikutnya.
func (d *Door) Admit(qr, gate string, at time.Time) Result {
	r := d.Check(qr)
	if r.Verdict == Welcome {
		d.Entered = append(d.Entered, Entry{r.Code, gate, at})
	}
	return r
}
