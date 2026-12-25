package scan

import (
	"math/rand/v2"
	"strings"
	"testing"

	"rsc.io/qr"
)

// frame menggambar QR di tengah gambar kamera 640x480 yang buram dan
// berbintik, dengan huruf gelap dan latar terang seperti layar redup.
func frame(t testing.TB, text string, scale, noise int) []byte {
	t.Helper()
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		t.Fatal(err)
	}
	const w, h = 640, 480
	r := rand.New(rand.NewPCG(1, 2))
	rgba := make([]byte, 4*w*h)
	left, top := (w-code.Size*scale)/2, (h-code.Size*scale)/2
	for i := range w * h {
		x, y := i%w-left, i/w-top
		v := 170
		if x >= 0 && y >= 0 && code.Black(x/scale, y/scale) {
			v = 60
		}
		v += r.IntN(2*noise+1) - noise
		copy(rgba[4*i:], []byte{byte(v), byte(v), byte(v), 255})
	}
	return rgba
}

func TestQR(t *testing.T) {
	want := "TK1:" + strings.Repeat("A2B3C", 27)
	for _, noise := range []int{0, 10, 25} {
		got, ok := QR(frame(t, want, 6, noise), 640, 480)
		if !ok || got != want {
			t.Errorf("bintik %d: %q, %v", noise, got, ok)
		}
	}
	blank := make([]byte, 4*640*480)
	for name, tc := range map[string]struct {
		rgba []byte
		w, h int
	}{
		"polos": {blank, 640, 480}, "terpotong": {blank[:100], 640, 480},
		"nol": {nil, 0, 0}, "negatif": {nil, -1, -1},
	} {
		if text, ok := QR(tc.rgba, tc.w, tc.h); ok {
			t.Errorf("%s: terbaca %q", name, text)
		}
	}
}

func BenchmarkQR(b *testing.B) {
	rgba := frame(b, "TK1:"+strings.Repeat("A2B3C", 27), 6, 10)
	for b.Loop() {
		if _, ok := QR(rgba, 640, 480); !ok {
			b.Fatal("tidak terbaca")
		}
	}
}
