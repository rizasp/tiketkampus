package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/auth"
	"tiketkampus/internal/db"
	"tiketkampus/internal/db/dbtest"
	"tiketkampus/internal/event"
	"tiketkampus/internal/llm"
)

type fakeModel struct{}

func (fakeModel) Stream(ctx context.Context, _ llm.Request,
	onText func(string)) (llm.Answer, error) {
	// Jawaban boleh lebih lama daripada batas request biasa.
	if d, ok := ctx.Deadline(); ok && time.Until(d) <= patience {
		return llm.Answer{}, context.DeadlineExceeded
	}
	// Baris baru dan tag HTML harus selamat sampai ke klien sebagai
	// teks, tanpa memecah peristiwa SSE.
	const text = "Baris satu\n\nevent: palsu <b>"
	onText(text)
	return llm.Answer{Message: llm.Message{Content: text},
		Stop: "stop", Usage: llm.Usage{Input: 10, Output: 5}}, nil
}

func newAssistantApp(t *testing.T) http.Handler {
	pool := dbtest.New(t)
	if err := db.Seed(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	users := auth.NewMemoryRepository()
	for _, u := range []string{"panitia@hmif.example", "a@b.example",
		"c@d.example"} {
		users.AddUser(u, "Nama", auth.Attendee, pw)
	}
	users.AddUser("rina@mhs.example", "Rina", auth.Attendee, pw)
	app := &App{Log: log, Auth: auth.NewService(users, time.Now),
		Events: event.NewService(event.NewPostgresRepository(pool),
			time.Now),
		Assistant: assistant.New(assistant.Service{
			Store: &assistant.Store{DB: pool}, Model: fakeModel{},
			Name: "tiruan", Closing: context.Background(), Now: time.Now,
			Log: log, Limits: assistant.Limits{PerUser: 2, Budget: 1,
				Parallel: 1}})}
	return checkContract(t, app.Handler())
}

const askPath = "/api/v1/assistant/messages"

func TestAskStreams(t *testing.T) {
	h := newAssistantApp(t)
	c := login(t, h, "rina@mhs.example")
	rec := do(h, "POST", askPath, `{"question":"halo"}`, c)
	body := rec.Body.String()
	if rec.Code != 200 || strings.Count(body, "\nevent: ") != 2 ||
		!strings.HasPrefix(body, "event: start\n") ||
		!strings.Contains(body, "event: text\ndata: \"Baris satu\\n\\n"+
			"event: palsu \\u003cb\\u003e\"\n\n") ||
		!strings.Contains(body, "event: done\n") {
		t.Fatalf("%d %s", rec.Code, body)
	}
	_, id, _ := strings.Cut(body, `"id":"`)
	rating := askPath + "/" + id[:36] + "/rating"
	for _, x := range []struct {
		user, body string
		want       int
	}{
		{"a@b.example", `{"rating":1}`, 404},
		{"rina@mhs.example", `{"rating":2}`, 422},
		{"rina@mhs.example", `{"rating":1}`, 204},
	} {
		rec := do(h, "PUT", rating, x.body, login(t, h, x.user))
		if rec.Code != x.want {
			t.Errorf("%s %s: %d", x.user, x.body, rec.Code)
		}
	}
	do(h, "POST", askPath, `{"question":"dua"}`, c)
	rec = do(h, "POST", askPath, `{"question":"tiga"}`, c)
	if rec.Code != 429 || !strings.Contains(rec.Body.String(),
		"assistant-quota") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	_, conv, _ := strings.Cut(body, `"conversation_id":"`)
	for _, want := range []int{204, 404} { // yang kedua sudah tidak ada
		rec = do(h, "DELETE", "/api/v1/assistant/conversations/"+
			conv[:36], "", c)
		if rec.Code != want {
			t.Fatalf("hapus: %d %s", rec.Code, rec.Body)
		}
	}
}

func TestAskRejects(t *testing.T) {
	h := newAssistantApp(t)
	c := login(t, h, "rina@mhs.example")
	if rec := do(h, "POST", askPath, `{"question":"a"}`, nil); rec.Code !=
		401 {
		t.Errorf("tamu: %d", rec.Code)
	}
	for _, body := range []string{`{"question":" "}`,
		`{"question":"` + strings.Repeat("é", 501) + `"}`,
		`{"question":"a","conversation_id":"1"}`} {
		if rec := do(h, "POST", askPath, body, c); rec.Code != 422 {
			t.Errorf("%.40s: %d", body, rec.Code)
		}
	}
	// Tanpa TIKET_LLM_URL seluruh fitur menjawab 503.
	off := newTestApp(t)
	rec := do(off, "POST", askPath, `{"question":"a"}`,
		login(t, off, "rina@mhs.example"))
	if rec.Code != 503 {
		t.Errorf("dimatikan: %d", rec.Code)
	}
}

func TestEventInfo(t *testing.T) {
	h := newTestApp(t)
	const path = "/api/v1/events/1/info"
	const items = `{"items":[{"question":"Parkir?","answer":"Utara"}]}`
	owner := login(t, h, "panitia@hmif.example")
	for _, x := range []struct {
		email, etag string
		want        int
	}{
		{"rina@mhs.example", `"v1"`, 403}, {"ukm@musik.example", `"v1"`, 404},
		{"panitia@hmif.example", `"v9"`, 412},
		{"panitia@hmif.example", `"v1"`, 200},
		{"panitia@hmif.example", `"v1"`, 412},
	} {
		rec := do(h, "PUT", path, items, login(t, h, x.email),
			"If-Match: "+x.etag)
		if rec.Code != x.want {
			t.Errorf("%s %s: %d", x.email, x.etag, rec.Code)
		}
	}
	if rec := do(h, "PUT", path, items, owner); rec.Code != 428 {
		t.Errorf("tanpa If-Match: %d", rec.Code)
	}
	if rec := do(h, "PUT", path, `{"items":[{"question":"","answer":""}]}`,
		owner, "If-Match: *"); rec.Code != 422 {
		t.Errorf("kosong: %d", rec.Code)
	}
	rec := do(h, "GET", path, "", nil)
	if rec.Header().Get("ETag") != `"v2"` ||
		!strings.Contains(rec.Body.String(), "Utara") {
		t.Errorf("%s %s", rec.Header().Get("ETag"), rec.Body)
	}
}
