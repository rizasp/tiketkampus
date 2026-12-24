package debug

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestListen(t *testing.T) {
	for _, addr := range []string{":0", "0.0.0.0:0", "192.0.2.1:0",
		"localhost:0", "[::]:0", "6060"} {
		if l, err := Listen(addr); err == nil {
			l.Close()
			t.Errorf("%q seharusnya ditolak", addr)
		}
	}
	l, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
}

func TestHandler(t *testing.T) {
	for _, path := range []string{"", "heap", "goroutineleak"} {
		rec := httptest.NewRecorder()
		Handler().ServeHTTP(rec, httptest.NewRequest("GET",
			"/debug/pprof/"+path, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%q: %d", path, rec.Code)
		}
	}
}
