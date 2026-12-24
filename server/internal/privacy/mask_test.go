package privacy

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	for in, want := range map[string]string{
		"tulis ke rina.w@mhs.kampus.ac.id ya":                "tulis ke [email] ya",
		"NIK 3273015502060001":                               "NIK [nomor 16 angka]",
		"kartu 4111 1111 1111 1111":                          "kartu [nomor 16 angka]",
		"wa 0812-3456-7890 atau +628123456789":               "wa [nomor ponsel] atau [nomor ponsel]",
		"harga 75.000 tanggal 24-12-2026":                    "harga 75.000 tanggal 24-12-2026",
		"GET /berhenti/d223d7c1-f000-47f6-bbbc-343bf8014747": "GET /berhenti/[rahasia]",
		"pesanan 1234567890, id 08fa12":                      "pesanan 1234567890, id 08fa12",
	} {
		if got := Mask(in); got != want {
			t.Errorf("%q menjadi %q", in, got)
		}
	}
}

func TestMaskAttr(t *testing.T) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out,
		&slog.HandlerOptions{ReplaceAttr: MaskAttr}))
	log.Error("gagal untuk a@b.example", "err",
		errors.New("Key (email)=(rina@mhs.example) already exists"),
		slog.Group("g", "to", "rina@mhs.example"), "lama", 12)
	if strings.Contains(out.String(), "@") ||
		!strings.Contains(out.String(), `"lama":12`) {
		t.Error(out.String())
	}
}
