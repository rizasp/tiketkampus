package web

import "testing"

// TestLoginBehindProxy: di belakang proxy, semua request datang dari
// satu alamat TCP. Penebak tidak boleh ikut mengunci pengguna lain, dan
// tidak dapat berganti alamat dengan mengarang headernya sendiri.
func TestLoginBehindProxy(t *testing.T) {
	h := newTestApp(t, func(a *App) { a.BehindProxy = true })
	try := func(email, password, forwarded string) int {
		return do(h, "POST", "/api/v1/sessions", `{"email":"`+email+
			`","password":"`+password+`"}`, nil,
			"X-Forwarded-For: "+forwarded).Code
	}
	guess := func(i int) int { // alamat karangan, lalu yang ditulis proxy
		n := string(rune('a'+i/26)) + string(rune('a'+i%26))
		return try(n+"@mhs.example", "tebakan", "192.0.2."+n+", 192.0.2.10")
	}
	for i := range 50 {
		guess(i)
	}
	if code := guess(50); code != 429 {
		t.Errorf("penebak ke-51: %d, seharusnya 429", code)
	}
	if code := try("rina@mhs.example", pw, "198.51.100.7"); code != 201 {
		t.Errorf("Rina dari alamat lain: %d, seharusnya 201", code)
	}
}
