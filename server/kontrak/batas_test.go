package kontrak

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// technical boleh dipakai semua layanan: tidak ada aturan bisnis di
// dalamnya. Paket lain di internal/ milik aplikasi utama.
var technical = []string{"broker", "db", "jobs", "observe", "outbound",
	"outbox", "service"}

// TestBoundaries menjaga garis potongnya. Satu import yang salah sudah
// cukup untuk membuat dua layanan harus di-deploy bersama.
func TestBoundaries(t *testing.T) {
	uses := func(program string) (list []string) {
		out, err := exec.Command("go", "list", "-deps",
			"tiketkampus/cmd/"+program).Output()
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(out)) {
			name, ours := strings.CutPrefix(strings.TrimSpace(line),
				"tiketkampus/internal/")
			if ours && !slices.Contains(technical, name) {
				list = append(list, name)
			}
		}
		return list
	}
	if got := uses("pembayaran"); !slices.Equal(got,
		[]string{"payment"}) {
		t.Errorf("pembayaran memakai %v", got)
	}
	if got := uses("notifikasi"); got != nil {
		t.Errorf("notifikasi memakai %v", got)
	}
	if slices.Contains(uses("tiketkampus"), "payment") {
		t.Error("aplikasi utama kembali mengenal gerbang pembayaran")
	}
}
