package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/event"
	"tiketkampus/internal/order"
	"tiketkampus/internal/payment"
	"tiketkampus/internal/storage"
)

const pw = "kata sandi yang cukup panjang"

// newTestApp memakai jam tetap (1 Januari 2027), repository memori,
// dan empat pengguna dengan peran berbeda. Acara 1 dan 3 milik
// pengguna 1, acara 2 milik pengguna 2 (lihat event.SeedAt). change
// boleh mengganti sebagian dependensinya.
func newTestApp(t *testing.T, change ...func(*App)) http.Handler {
	t.Helper()
	now := func() time.Time {
		return time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	users := auth.NewMemoryRepository()
	users.AddUser("panitia@hmif.example", "HMIF", auth.Organizer, pw)
	users.AddUser("ukm@musik.example", "UKM", auth.Organizer, pw)
	users.AddUser("admin@tk.example", "Admin", auth.Admin, pw)
	users.AddUser("rina@mhs.example", "Rina", auth.Attendee, pw)
	events := event.NewMemoryRepository(event.SeedAt(now()))
	app := &App{
		Payments:       fakePayments{},
		Privacy:        &fakePrivacy{},
		PrivacyContact: "privasi@kampus.example",
		Payment:        payment.Config{URL: "https://bayar.example", Secret: pw},
		Events:         event.NewService(events, now),
		Orders:         order.NewService(stubOrders{}, now),
		Auth:           auth.NewService(users, now),
		Posters:        fakePosters{},
		Push:           fakePush{},
		Limiter:        &RateLimiter{Rate: 1, Burst: 20},
		CORSOrigins:    []string{"http://localhost:5173"},
		BaseURL:        "https://tiket.kampus.example",
		WebDir:         "testdata",
		Log:            slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	for _, f := range change {
		f(app)
	}
	return checkContract(t, app.Handler())
}

// do mengirim request; cookie boleh nil, body boleh kosong. Pasangan
// header tambahan diberikan sebagai "Nama: nilai".
func do(h http.Handler, method, path, body string, c *http.Cookie,
	headers ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, kv := range headers {
		k, v, _ := strings.Cut(kv, ": ")
		req.Header.Set(k, v)
	}
	if c != nil {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// login masuk sebagai email dan mengembalikan cookie sesinya.
func login(t *testing.T, h http.Handler, email string) *http.Cookie {
	t.Helper()
	rec := do(h, "POST", "/api/v1/sessions",
		`{"email":"`+email+`","password":"`+pw+`"}`, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("login %s: %d %s", email, rec.Code, rec.Body)
	}
	return rec.Result().Cookies()[0]
}

// TestListEventsPages mengikuti field next sampai habis: setiap
// acara mendatang muncul tepat sekali, berurutan, dan filter q ikut
// terbawa ke halaman berikutnya.
func TestListEventsPages(t *testing.T) {
	h := newTestApp(t)
	var ids []int
	next := "/api/v1/events?limit=2"
	for pages := 0; next != ""; pages++ {
		if pages == 5 {
			t.Fatal("paging tidak berhenti")
		}
		rec := do(h, "GET", next, "", nil)
		var page Collection[event.Event]
		if err := json.NewDecoder(rec.Body).Decode(&page); err != nil {
			t.Fatal(err)
		}
		for _, e := range page.Items {
			ids = append(ids, e.ID)
		}
		next = page.Next
	}
	if fmt.Sprint(ids) != "[1 2 3]" {
		t.Errorf("acara = %v, seharusnya [1 2 3]", ids)
	}

	rec := do(h, "GET", "/api/v1/events?q=konser", "", nil)
	if !strings.Contains(rec.Body.String(), `"items":[{"id":2,`) {
		t.Errorf("cari konser: %s", rec.Body)
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x",
		"cursor=%21%21", "q=" + strings.Repeat("a", 101)} {
		rec := do(h, "GET", "/api/v1/events?"+q, "", nil)
		if rec.Code != 400 || !strings.Contains(rec.Body.String(),
			`"parameter":"`) {
			t.Errorf("%s: %d %s", q, rec.Code, rec.Body)
		}
	}
	// Cursor dari daftar tanpa q tidak berlaku untuk pencarian lain.
	rec = do(h, "GET", "/api/v1/events?limit=1", "", nil)
	var first Collection[event.Event]
	json.NewDecoder(rec.Body).Decode(&first)
	rec = do(h, "GET", strings.Replace(first.Next, "limit=1",
		"limit=1&q=konser", 1), "", nil)
	if rec.Code != 400 {
		t.Errorf("cursor dari pencarian lain: %d", rec.Code)
	}
}

// TestUnstorableText: byte nol dan UTF-8 yang rusak ditolak oleh
// PostgreSQL, tetapi diterima repository memori. Jawabannya 400.
func TestUnstorableText(t *testing.T) {
	db := dbtest.New(t)
	h := newTestApp(t, func(a *App) {
		a.Events = event.NewService(event.NewPostgresRepository(db),
			time.Now)
		a.Auth = auth.NewService(auth.NewPostgresRepository(db), time.Now)
	})
	for _, tc := range []struct{ method, path, body string }{
		{"GET", "/?q=a%00", ""},
		{"GET", "/api/v1/events?q=a%00", ""},
		{"GET", "/api/v1/events?q=%FF", ""},
		{"POST", "/api/v1/users", `{"email":"nol@mhs.example",
			"name":"a\u0000", "password":"kata-sandi-yang-panjang"}`},
		{"POST", "/api/v1/sessions", `{"email":"a\u0000@mhs.example",
			"password":"kata-sandi-yang-panjang"}`},
	} {
		rec := do(h, tc.method, tc.path, tc.body, nil)
		if rec.Code != 400 {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, rec.Code,
				rec.Body)
		}
	}
}

// TestTicketTypesOnlyInList: daftar memuat jenis tiket, detail tidak,
// karena sisa kuota berubah tanpa mengubah ETag acara.
func TestTicketTypesOnlyInList(t *testing.T) {
	h := newTestApp(t)
	list := do(h, "GET", "/api/v1/events", "", nil).Body.String()
	want := `"ticket_types":[{"id":1,"name":"Umum",` +
		`"price":50000,"left":200}`
	if !strings.Contains(list, want) {
		t.Errorf("daftar tidak memuat %s:\n%s", want, list)
	}
	one := do(h, "GET", "/api/v1/events/1", "", nil).Body.String()
	if !strings.Contains(one, `"category":"Seminar"`) ||
		strings.Contains(one, "ticket_types") {
		t.Errorf("detail acara: %s", one)
	}
}

// TestProblemDetails memeriksa bentuk kesalahan RFC 9457.
func TestProblemDetails(t *testing.T) {
	rec := do(newTestApp(t), "GET", "/api/v1/events/99", "", nil)
	var p Problem
	json.NewDecoder(rec.Body).Decode(&p)
	if rec.Code != 404 || p.Status != 404 ||
		rec.Result().Header.Get("Content-Type") !=
			"application/problem+json" ||
		p.Type != problemBase+"not-found" ||
		p.Instance != "/api/v1/events/99" || p.RequestID == "" {
		t.Errorf("problem = %d %+v", rec.Code, p)
	}
	rec = do(newTestApp(t), "GET", "/api/v1/tidak-ada", "", nil)
	if rec.Code != 404 || !strings.Contains(rec.Body.String(),
		`"type":"https://tiket.kampus.example/problems/not-found"`) {
		t.Errorf("rute tak dikenal: %d %s", rec.Code, rec.Body)
	}
}

func TestAuthFlow(t *testing.T) {
	h := newTestApp(t)
	reg := `{"email":"sari@mhs.example","name":"Sari","password":"` +
		pw + `"}`
	tests := []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/v1/users", reg, http.StatusCreated},
		{"POST", "/api/v1/users", reg, http.StatusConflict},
		{"POST", "/api/v1/users", `{"email":"x@y.example","name":"X",` +
			`"password":"pendek"}`, http.StatusUnprocessableEntity},
		{"POST", "/api/v1/sessions", `{"email":"sari@mhs.example",` +
			`"password":"salah"}`, http.StatusUnauthorized},
		{"GET", "/api/v1/users/me", "", http.StatusUnauthorized},
	}
	for _, tc := range tests {
		rec := do(h, tc.method, tc.path, tc.body, nil)
		if rec.Code != tc.want {
			t.Errorf("%s %s %s: %d, seharusnya %d", tc.method, tc.path,
				tc.body, rec.Code, tc.want)
		}
		if rec.Code == 401 && rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: 401 tanpa WWW-Authenticate", tc.path)
		}
	}

	c := login(t, h, "sari@mhs.example")
	if c.Name != "sesi" || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("cookie sesi = %+v", c)
	}
	rec := do(h, "GET", "/api/v1/users/me", "", c)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(),
		`"role":"attendee"`) {
		t.Errorf("me: %d %s", rec.Code, rec.Body)
	}
	if rec = do(h, "DELETE", "/api/v1/sessions/current", "", c); rec.Code !=
		http.StatusNoContent || rec.Result().Cookies()[0].MaxAge >= 0 {
		t.Errorf("logout: %d %v", rec.Code, rec.Result().Cookies())
	}
	// Cookie lama yang disalin penyerang tidak berlaku lagi.
	if rec = do(h, "GET", "/api/v1/users/me", "", c); rec.Code != 401 {
		t.Errorf("me setelah logout: %d", rec.Code)
	}
}

func TestCrossOriginRejected(t *testing.T) {
	h := newTestApp(t)
	req := httptest.NewRequest("POST", "/api/v1/sessions",
		strings.NewReader(`{"email":"rina@mhs.example","password":"`+pw+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("request lintas situs: %d, seharusnya 403", rec.Code)
	}
}

// stubOrders menggantikan basis data: jenis tiket 1 selalu tersedia,
// jenis tiket 2 selalu habis; pesanan 7 milik pengguna 4 (Rina), dan
// bagi pengguna 3 (admin) pesanan 7 sudah lunas.
type stubOrders struct{}

func (stubOrders) TicketTypes(context.Context, int) ([]order.TicketType,
	error) {
	return []order.TicketType{{ID: 1, Name: "Umum", Left: 5}}, nil
}

func (stubOrders) Place(_ context.Context, userID int, in order.PlaceInput,
	key string, _ time.Time) (order.Order, error) {
	switch {
	case in.TicketTypeID == 2:
		return order.Order{}, order.ErrSoldOut
	case key == "dipakai" && in.Quantity != 2:
		return order.Order{}, order.ErrKeyReused
	}
	return order.Order{ID: 7, TicketTypeID: in.TicketTypeID,
		Quantity: in.Quantity, Status: "pending", Tickets: []string{},
		Replayed: key == "dipakai"}, nil
}

func (stubOrders) ByUser(context.Context, int, int, int) ([]order.Order,
	error) {
	return []order.Order{{ID: 7, Status: "pending", Tickets: []string{}}},
		nil
}

func (stubOrders) Get(_ context.Context, id, userID int) (order.Order,
	error) {
	if id == 7 && userID == 3 { // admin melihat pesanan yang lunas
		return order.Order{ID: 7, Status: "paid", Tickets: []string{}}, nil
	}
	if id != 7 || userID != 4 {
		return order.Order{}, order.ErrOrderNotFound
	}
	return order.Order{ID: 7, Status: "pending", Tickets: []string{},
		Deadline: stubDeadline}, nil
}

func (stubOrders) Cancel(_ context.Context, id, userID int) error {
	if userID == 3 {
		return order.ErrNotCancellable
	}
	if id != 7 || userID != 4 {
		return order.ErrOrderNotFound
	}
	return nil
}

var stubDeadline = order.Deadline{ExpiresAt: time.Unix(1.8e9, 0),
	ExpiresIn: 600, CanExtend: true}

func (stubOrders) Extend(ctx context.Context, id, userID int) (order.Order,
	error) {
	if userID == 3 {
		return order.Order{}, order.ErrNotExtendable
	}
	return stubOrders{}.Get(ctx, id, userID)
}

// Jenis tiket 3 dijual lewat antrean.
func (stubOrders) Queued(_ context.Context, id int) (bool, error) {
	return id == 3, nil
}

func (stubOrders) Enqueue(context.Context, int, order.PlaceInput,
	string) (order.Request, error) {
	return order.Request{ID: "q1", State: "queued", Position: 450}, nil
}

func (stubOrders) Request(_ context.Context, id string,
	userID int) (order.Request, error) {
	if userID != 4 {
		return order.Request{}, order.ErrOrderNotFound
	}
	if id == "q2" {
		return order.Request{ID: id, State: "failed",
			Problem: "sold-out"}, nil
	}
	return order.Request{ID: id, State: "queued", Position: 1}, nil
}

func TestAPIOrders(t *testing.T) {
	h := newTestApp(t)
	body := `{"ticket_type_id":1,"quantity":2}`
	if rec := do(h, "POST", "/api/v1/orders", body, nil); rec.Code != 401 {
		t.Fatalf("tanpa login: %d, seharusnya 401", rec.Code)
	}
	rina := login(t, h, "rina@mhs.example")
	tests := []struct {
		body, key string
		want      int
	}{
		{body, "", http.StatusCreated},
		{`{"ticket_type_id":2,"quantity":1}`, "", http.StatusConflict},
		{`{"ticket_type_id":1,"quantity":9}`, "",
			http.StatusUnprocessableEntity},
		// Field email dari Bab 8 kini ditolak sebagai field asing.
		{`{"ticket_type_id":1,"quantity":1,"email":"lain@x.example"}`,
			"", http.StatusBadRequest},
		{body, `"dipakai"`, http.StatusCreated},
		{`{"ticket_type_id":1,"quantity":1}`, `"dipakai"`,
			http.StatusUnprocessableEntity},
		{body, `""`, http.StatusBadRequest},
	}
	for _, tc := range tests {
		var hdr []string
		if tc.key != "" {
			hdr = []string{"Idempotency-Key: " + tc.key}
		}
		rec := do(h, "POST", "/api/v1/orders", tc.body, rina, hdr...)
		if rec.Code != tc.want {
			t.Errorf("%s %s: %d, seharusnya %d", tc.key, tc.body,
				rec.Code, tc.want)
		}
		if rec.Code == 201 && (rec.Header().Get("Location") !=
			"/api/v1/orders/7" || (tc.key != "") !=
			(rec.Header().Get("Idempotent-Replayed") == "true")) {
			t.Errorf("%s: header %v", tc.key, rec.Header())
		}
	}
	// Kunci yang dikirim tetapi kosong tidak melindungi siapa pun.
	if rec := do(h, "POST", "/api/v1/orders", body, rina,
		"Idempotency-Key: "); rec.Code != http.StatusBadRequest {
		t.Errorf("kunci kosong: %d", rec.Code)
	}
	for _, tc := range []struct {
		path string
		c    *http.Cookie
		want int
	}{{"/api/v1/orders/7", rina, 200}, {"/api/v1/orders/8", rina, 404},
		{"/api/v1/orders", rina, 200}, {"/api/v1/orders/x", rina, 404}} {
		if rec := do(h, "GET", tc.path, "", tc.c); rec.Code != tc.want {
			t.Errorf("GET %s: %d", tc.path, rec.Code)
		}
	}
	hmif := login(t, h, "panitia@hmif.example")
	for _, tc := range []struct {
		c    *http.Cookie
		want int
	}{{hmif, 404}, {rina, 204}} {
		if rec := do(h, "POST", "/api/v1/orders/7/cancel", "",
			tc.c); rec.Code != tc.want {
			t.Errorf("batal oleh %v: %d, seharusnya %d", tc.c.Value[:4],
				rec.Code, tc.want)
		}
	}
}

// fakePosters menggantikan object storage. Objek berkunci "...png"
// berisi PNG sungguhan; berkunci "...-palsu.png" berisi HTML.
type fakePosters struct{}

func (fakePosters) PresignPut(_ context.Context, key, _ string, _ int64,
	_ time.Duration) (string, error) {
	return "https://s3.example/" + key + "?X-Amz-Signature=abc", nil
}

func (fakePosters) PresignGet(_ context.Context, key string,
	_ time.Duration) (string, error) {
	return "https://s3.example/" + key + "?X-Amz-Signature=def", nil
}

func (fakePosters) Stat(_ context.Context, key string) (storage.Object,
	error) {
	if strings.HasSuffix(key, "-hilang.png") {
		return storage.Object{}, storage.ErrNotFound
	}
	return storage.Object{Size: 1000, ContentType: "image/png"}, nil
}

func (fakePosters) Peek(_ context.Context, key string, _ int64) ([]byte,
	error) {
	if strings.HasSuffix(key, "-palsu.png") {
		return []byte("<html><script>alert(1)</script>"), nil
	}
	return []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), nil
}

func TestPosterAccess(t *testing.T) {
	h := newTestApp(t)
	cookies := map[string]*http.Cookie{"": nil}
	for _, u := range []string{"panitia@hmif.example", "ukm@musik.example",
		"admin@tk.example", "rina@mhs.example"} {
		cookies[u] = login(t, h, u)
	}
	in := `{"content_type":"image/png","size":1000}`
	tests := []struct {
		user  string
		event string
		want  int
	}{
		{"", "1", http.StatusUnauthorized},
		{"rina@mhs.example", "1", http.StatusForbidden}, // peran
		{"ukm@musik.example", "1", http.StatusNotFound}, // bukan miliknya
		{"ukm@musik.example", "2", http.StatusCreated},  // miliknya
		{"panitia@hmif.example", "1", http.StatusCreated},
		{"admin@tk.example", "2", http.StatusCreated}, // admin
		{"admin@tk.example", "99", http.StatusNotFound},
	}
	for _, tc := range tests {
		rec := do(h, "POST", "/api/v1/events/"+tc.event+"/poster-uploads",
			in, cookies[tc.user])
		if rec.Code != tc.want {
			t.Errorf("%q -> acara %s: %d, seharusnya %d", tc.user,
				tc.event, rec.Code, tc.want)
		}
	}

	hmif := cookies["panitia@hmif.example"]
	for key, want := range map[string]int{
		"events/2/poster-abc.png":    422, // kunci acara lain
		"events/1/poster-hilang.png": 422, // belum diunggah
		"events/1/poster-palsu.png":  422, // isi bukan PNG
	} {
		rec := do(h, "PUT", "/api/v1/events/1/poster",
			`{"key":"`+key+`"}`, hmif)
		if rec.Code != want {
			t.Errorf("pasang %s: %d %s", key, rec.Code, rec.Body)
		}
	}
	rec := do(h, "PUT", "/api/v1/events/1/poster",
		`{"key":"events/1/poster-abc.png"}`, hmif)
	if rec.Code != 200 || rec.Header().Get("ETag") != `"v2"` {
		t.Errorf("pasang poster: %d %s", rec.Code, rec.Header())
	}
	rec = do(h, "GET", "/api/v1/events/1", "", nil)
	if !strings.Contains(rec.Body.String(),
		`"poster_url":"/api/v1/events/1/poster"`) {
		t.Errorf("poster_url tidak ada: %s", rec.Body)
	}
	rec = do(h, "GET", "/api/v1/events/1/poster", "", nil)
	if rec.Code != 302 || !strings.HasPrefix(rec.Header().Get("Location"),
		"https://s3.example/events/1/poster-abc.png?") {
		t.Errorf("poster: %d %v", rec.Code, rec.Header())
	}
}

// TestConditionalUpdate: dua penyunting membaca versi yang sama; yang
// kedua menyimpan ditolak 412 alih-alih menimpa perubahan pertama.
func TestConditionalUpdate(t *testing.T) {
	h := newTestApp(t)
	hmif := login(t, h, "panitia@hmif.example")
	rec := do(h, "GET", "/api/v1/events/1", "", nil)
	tag := rec.Header().Get("ETag")
	if tag != `"v1"` {
		t.Fatalf("ETag = %q", tag)
	}
	if rec = do(h, "GET", "/api/v1/events/1", "", nil,
		"If-None-Match: "+tag); rec.Code != 304 {
		t.Errorf("If-None-Match: %d, seharusnya 304", rec.Code)
	}
	patch := func(body string, hdr ...string) *httptest.ResponseRecorder {
		hdr = append(hdr, "Content-Type: application/merge-patch+json")
		return do(h, "PATCH", "/api/v1/events/1", body, hmif, hdr...)
	}
	tests := []struct {
		body, ifMatch string
		want          int
	}{
		{`{"venue":"Aula Barat"}`, "", 428},
		{`{"venue":"Aula Barat"}`, `W/"v1"`, 412}, // ETag lemah
		{`{"title":""}`, `"v1"`, 422},
		{`{"venue":null}`, `"v1"`, 422}, // null = hapus field wajib
		{`{"venue":"X","foo":1}`, `"v1"`, 400},
		{`{"venue":"Aula Barat"}`, `"v1"`, 200},  // penyunting A
		{`{"title":"Seminar Web"}`, `"v1"`, 412}, // penyunting B
		{`{"title":"Seminar Web"}`, `"v2"`, 200}, // B setelah GET ulang
	}
	for _, tc := range tests {
		var hdr []string
		if tc.ifMatch != "" {
			hdr = []string{"If-Match: " + tc.ifMatch}
		}
		if rec := patch(tc.body, hdr...); rec.Code != tc.want {
			t.Errorf("%s %s: %d %s", tc.ifMatch, tc.body, rec.Code,
				rec.Body)
		}
	}
	rec = do(h, "GET", "/api/v1/events/1", "", nil)
	if !strings.Contains(rec.Body.String(), `"venue":"Aula Barat"`) ||
		rec.Header().Get("ETag") != `"v3"` {
		t.Errorf("hasil akhir: %s %s", rec.Header(), rec.Body)
	}
	// application/json biasa ditolak: semantik PATCH bergantung pada
	// media type badan pesannya.
	if rec = do(h, "PATCH", "/api/v1/events/1", `{}`, hmif,
		`If-Match: "v3"`); rec.Code != 415 {
		t.Errorf("PATCH JSON biasa: %d", rec.Code)
	}
	ukm := login(t, h, "ukm@musik.example")
	if rec = do(h, "PATCH", "/api/v1/events/1", `{}`, ukm,
		`If-Match: "v3"`); rec.Code != 404 {
		t.Errorf("PATCH acara orang lain: %d", rec.Code)
	}
}

func TestRateLimit(t *testing.T) {
	h := newTestApp(t)
	rina := login(t, h, "rina@mhs.example")
	body := `{"ticket_type_id":2,"quantity":1}` // selalu 409, tak apa
	codes := map[int]int{}
	var retry string
	for range 25 {
		rec := do(h, "POST", "/api/v1/orders", body, rina)
		codes[rec.Code]++
		if rec.Code == 429 {
			retry = rec.Header().Get("Retry-After")
		}
	}
	if codes[409] != 20 || codes[429] != 5 || retry != "1" {
		t.Errorf("kode = %v, Retry-After = %q", codes, retry)
	}
	// Pengguna lain punya ember sendiri.
	hmif := login(t, h, "panitia@hmif.example")
	if rec := do(h, "POST", "/api/v1/orders", body, hmif); rec.Code != 409 {
		t.Errorf("pengguna lain: %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	h := newTestApp(t)
	pre := func(origin string) *httptest.ResponseRecorder {
		return do(h, "OPTIONS", "/api/v1/orders", "", nil,
			"Origin: "+origin, "Access-Control-Request-Method: POST",
			"Access-Control-Request-Headers: content-type,idempotency-key")
	}
	rec := pre("http://localhost:5173")
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") !=
		"http://localhost:5173" || !strings.Contains(rec.Header().Get(
		"Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Errorf("preflight diizinkan: %d %v", rec.Code, rec.Header())
	}
	if rec = pre("https://jahat.example"); rec.Header().Get(
		"Access-Control-Allow-Origin") != "" {
		t.Errorf("origin asing mendapat izin: %v", rec.Header())
	}
	// Origin yang diizinkan CORS juga lolos perlindungan CSRF.
	rina := `{"email":"rina@mhs.example","password":"` + pw + `"}`
	for origin, want := range map[string]int{
		"http://localhost:5173": 201, "https://jahat.example": 403} {
		rec := do(h, "POST", "/api/v1/sessions", rina, nil,
			"Origin: "+origin, "Sec-Fetch-Site: cross-site")
		if rec.Code != want {
			t.Errorf("login dari %s: %d, seharusnya %d", origin,
				rec.Code, want)
		}
	}
}
