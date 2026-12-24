package privacy

import (
	"log/slog"
	"regexp"
)

// Pola dibuat untuk Indonesia. Nomor 16 angka diperiksa lebih dulu dari
// nomor ponsel, yang dapat menjadi potongannya.
var patterns = []struct {
	*regexp.Regexp
	label string
}{
	{regexp.MustCompile(`[\w.+%-]+@[\w-]+(\.[\w-]+)+`), "[email]"},
	{regexp.MustCompile(`\b\d{4}([ -]?)\d{4}[ -]?\d{4}[ -]?\d{4}\b`),
		"[nomor 16 angka]"}, // NIK atau kartu
	{regexp.MustCompile(`(\+62|\b62|\b0)[ -]?8\d{2}[ -]?\d{3,4}[ -]?\d{3,4}\b`),
		"[nomor ponsel]"},
	// Tautan berhenti berlangganan bekerja tanpa login.
	{regexp.MustCompile(`/berhenti/[\w-]+`), "/berhenti/[rahasia]"},
}

// Mask menutup data pribadi yang bentuknya dapat dikenali. Nama dan
// cerita tidak dikenalinya: ini jaring, bukan izin untuk menulis apa saja.
func Mask(s string) string {
	for _, p := range patterns {
		s = p.ReplaceAllString(s, p.label)
	}
	return s
}

// MaskAttr dipasang di slog.HandlerOptions, sehingga melewati setiap
// baris log, juga yang ditulis orang yang belum membaca pedomannya.
func MaskAttr(_ []string, a slog.Attr) slog.Attr {
	switch v := a.Value.Any().(type) {
	case string:
		a.Value = slog.StringValue(Mask(v))
	case error:
		a.Value = slog.StringValue(Mask(v.Error()))
	}
	return a
}
