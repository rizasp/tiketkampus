package pass

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// Kunci contoh, hanya untuk test.
var (
	signer = must(seed("a") + "," + seed("b"))
	old    = must(seed("b")) // kunci sebelum diganti
	thief  = must(seed("c"))
)

func seed(letter string) string {
	return base64.StdEncoding.EncodeToString(
		[]byte(strings.Repeat(letter, 32)))
}

func must(seeds string) *Signer {
	s, err := NewSigner(seeds)
	if err != nil {
		panic(err)
	}
	return s
}

const (
	codeA = "TK-ABCDEFGHJK23"
	codeB = "TK-MNPQRSTUVWX4"
)

func newDoor(t testing.TB) *Door {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"event":       map[string]any{"id": 7, "title": "Konser Amal"},
		"public_keys": signer.Public(),
		"revoked":     []string{codeB},
		"entered":     []Entry{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var d Door
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return &d
}

func TestCheck(t *testing.T) {
	good := signer.Sign(Ticket{7, 3, codeA})
	past := old.Sign(Ticket{7, 3, codeA})
	gone := signer.Sign(Ticket{7, 3, codeB})
	other := signer.Sign(Ticket{8, 3, codeA})
	fake := thief.Sign(Ticket{7, 3, codeA})
	result := func(v Verdict, code string, typeID int) Result {
		return Result{Verdict: v, Code: code, TypeID: typeID}
	}
	for name, tc := range map[string]struct {
		qr   string
		want Result
	}{
		"asli":       {good, result(Welcome, codeA, 3)},
		"kunci lama": {past, result(Welcome, codeA, 3)},
		"dibatalkan": {gone, result(Revoked, codeB, 3)},
		"acara lain": {other, result(WrongEvent, codeA, 3)},
		"kunci lain": {fake, result(Forged, "", 0)},
		"terpotong":  {good[:len(good)-1], result(Forged, "", 0)},
		"tanpa isi":  {version, result(Forged, "", 0)},
		"kode saja":  {codeA, result(Unsigned, codeA, 0)},
		"diketik":    {" abcd efgh jk23\n", result(Unsigned, codeA, 0)},
		"QR lain":    {"https://kampus.example/menu", result(NotTicket, "", 0)},
		"kosong":     {"", result(NotTicket, "", 0)},
	} {
		if got := newDoor(t).Check(tc.qr); got != tc.want {
			t.Errorf("%s: %+v, seharusnya %+v", name, got, tc.want)
		}
	}
}

// TestEveryCharacter mengganti setiap karakter e-tiket yang asli, satu
// per satu. Tidak satu pun hasilnya boleh lolos.
func TestEveryCharacter(t *testing.T) {
	d, good := newDoor(t), signer.Sign(Ticket{7, 3, codeA})
	for i := range good {
		c := byte('A')
		if good[i] == c {
			c = 'B'
		}
		bad := good[:i] + string(c) + good[i+1:]
		if r := d.Check(bad); r.Verdict == Welcome {
			t.Errorf("karakter %d diganti, tetap diterima", i)
		}
	}
}

func TestAdmit(t *testing.T) {
	d, qr := newDoor(t), signer.Sign(Ticket{7, 3, codeA})
	at := time.Date(2027, 1, 20, 12, 2, 0, 0, time.UTC)
	if r := d.Admit(qr, "Utara", at); r.Verdict != Welcome {
		t.Fatalf("pertama: %+v", r)
	}
	r := d.Admit(qr, "Selatan", at.Add(time.Minute))
	if r.Verdict != Used || r.First == nil || r.First.Gate != "Utara" ||
		!r.First.At.Equal(at) || len(d.Entered) != 1 {
		t.Errorf("kedua: %+v", r)
	}
}

func TestSign(t *testing.T) {
	qr := signer.Sign(Ticket{1 << 31, 1<<32 - 1, codeA})
	got, err := Open(qr, signer.Public())
	if err != nil || got != (Ticket{1 << 31, 1<<32 - 1, codeA}) {
		t.Errorf("%+v, %v", got, err)
	}
	if len(qr) != 139 || strings.ToUpper(qr) != qr {
		t.Errorf("%d karakter: %s", len(qr), qr)
	}
	for _, code := range []string{"", "TK-1", "XX-ABCDEFGHJK23"} {
		if qr := signer.Sign(Ticket{7, 3, code}); qr != "" {
			t.Errorf("%q ditandatangani: %s", code, qr)
		}
	}
	for _, seed := range []string{"", "a", "bukan!", seed("a") + ","} {
		if _, err := NewSigner(seed); err == nil {
			t.Errorf("benih %q diterima", seed)
		}
	}
}

func FuzzCheck(f *testing.F) {
	f.Add(signer.Sign(Ticket{7, 3, codeA}))
	f.Add(codeA)
	f.Fuzz(func(t *testing.T, qr string) {
		d := newDoor(t)
		if d.Check(qr).Verdict == Welcome &&
			qr != signer.Sign(Ticket{7, 3, codeA}) {
			t.Errorf("%q diterima", qr)
		}
	})
}

func BenchmarkCheck(b *testing.B) {
	d, qr := newDoor(b), signer.Sign(Ticket{7, 3, codeA})
	for b.Loop() {
		if d.Check(qr).Verdict != Welcome {
			b.Fatal("ditolak")
		}
	}
}
