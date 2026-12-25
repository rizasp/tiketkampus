package main

import (
	"bytes"
	"fmt"

	"codeberg.org/go-pdf/fpdf"
	"rsc.io/qr"
)

// render membuat PDF ukuran A5, satu halaman untuk setiap tiket.
func render(t ticket) ([]byte, error) {
	pdf := fpdf.New("P", "mm", "A5", "")
	pdf.SetMargins(15, 18, 15)
	pdf.SetTitle("E-tiket "+t.Event, true)
	pdf.SetLang("id")
	// Huruf bawaan PDF hanya mengenal aksara Latin Barat.
	latin := pdf.UnicodeTranslatorFromDescriptor("")
	line := func(style string, size, height float64, text string) {
		pdf.SetFont("Helvetica", style, size)
		pdf.MultiCell(0, height, latin(text), "", "L", false)
	}
	for i, code := range t.Codes {
		pdf.AddPage()
		line("", 10, 6, "TiketKampus")
		line("B", 20, 9, t.Event)
		pdf.Ln(2)
		line("", 11, 6, when(t.StartsAt)+"\n"+t.Venue)
		pdf.Ln(4)
		line("B", 12, 7, fmt.Sprintf("%s, tiket %d dari %d", t.Type, i+1,
			len(t.Codes)))
		line("", 11, 6, "Pemesan: "+t.Name)

		content := code // petugas menanyakannya ke server
		if i < len(t.Passes) && t.Passes[i] != "" {
			content = t.Passes[i] // dapat diperiksa tanpa jaringan
		}
		image, err := qr.Encode(content, qr.M)
		if err != nil {
			return nil, err
		}
		png := fpdf.ImageOptions{ImageType: "PNG"}
		pdf.RegisterImageOptionsReader(code, png,
			bytes.NewReader(image.PNG()))
		pdf.ImageOptions(code, 44, pdf.GetY()+6, 60, 60, true, png, 0, "")
		pdf.Ln(4)
		pdf.SetFont("Courier", "B", 14)
		pdf.CellFormat(0, 8, code, "", 1, "C", false, 0, "")
		line("", 9, 5, fmt.Sprintf("Pesanan #%d. Tunjukkan kode ini di "+
			"pintu masuk. Setiap kode berlaku untuk satu orang.",
			t.OrderID))
	}
	var out bytes.Buffer
	err := pdf.Output(&out)
	return out.Bytes(), err
}
