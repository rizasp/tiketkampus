package web

import (
	"strings"
	"testing"
)

func TestVersion(t *testing.T) {
	rec := do(newTestApp(t), "GET", "/version", "", nil)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(),
		`"commit":`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control: %q", got) // jawaban lama menyesatkan
	}
}
