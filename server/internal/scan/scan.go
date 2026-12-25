// Package scan mencari kode QR di sebuah gambar. Hanya dipakai program
// pintu (cmd/gate), jadi server tidak membawanya.
package scan

import (
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// QR membaca kode QR dari gambar RGBA, empat byte per piksel, bentuk
// yang diberikan <canvas>. ok bernilai false bila tidak ada yang terbaca.
func QR(rgba []byte, width, height int) (text string, ok bool) {
	if width <= 0 || height <= 0 || len(rgba) != 4*width*height {
		return "", false
	}
	gray := make([]byte, width*height)
	for i := range gray {
		p := rgba[4*i : 4*i+3 : 4*i+3]
		gray[i] = byte((299*int(p[0]) + 587*int(p[1]) + 114*int(p[2])) /
			1000)
	}
	source, err := gozxing.NewPlanarYUVLuminanceSource(gray, width, height,
		0, 0, width, height, false)
	if err != nil {
		return "", false
	}
	bitmap, err := gozxing.NewBinaryBitmap(
		gozxing.NewHybridBinarizer(source))
	if err != nil {
		return "", false
	}
	found, err := qrcode.NewQRCodeReader().Decode(bitmap, nil)
	if err != nil {
		return "", false
	}
	return found.GetText(), true
}
