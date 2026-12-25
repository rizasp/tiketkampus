// luncur memeriksa situs dari luar, seperti pengunjung dan perayap
// melihatnya. Dijalankan sebelum peluncuran, lalu berkala oleh
// .github/workflows/jaga.yml.
//
//	luncur https://tiket.kampus.example
//	luncur -staging https://staging.tiket.kampus.example
//
// Kode keluarnya 1 bila ada yang gagal.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Site adalah situs yang diperiksa.
type Site struct {
	Base    *url.URL
	Staging bool // tidak boleh muncul di mesin pencari
	Client  *http.Client
}

// Page adalah satu jawaban yang sudah dibaca habis.
type Page struct {
	Status int
	Header http.Header
	Body   string
	TLS    *tls.ConnectionState
}

func (s *Site) get(ref string) (Page, error) {
	u, err := s.Base.Parse(ref)
	if err != nil {
		return Page{}, err
	}
	req, err := http.NewRequest("GET", u.String(), nil)
	if err != nil {
		return Page{}, err
	}
	req.Header.Set("User-Agent", "luncur (pemeriksa TiketKampus)")
	res, err := s.Client.Do(req)
	if err != nil {
		return Page{}, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return Page{res.StatusCode, res.Header, string(b), res.TLS}, err
}

// Check memeriksa satu hal. Teksnya menjelaskan yang ditemukan.
type Check struct {
	Name string
	Run  func(*Site) (string, error)
}

func main() {
	staging := flag.Bool("staging", false, "situs percobaan")
	ca := flag.String("ca", "", "sertifikat akar tambahan (uji lokal)")
	flag.Parse()
	base, err := url.Parse(flag.Arg(0))
	if err != nil || base.Scheme != "https" || base.Host == "" {
		fmt.Fprintln(os.Stderr, "pemakaian: luncur https://alamat")
		os.Exit(2)
	}
	roots, _ := x509.SystemCertPool()
	if *ca != "" {
		pem, err := os.ReadFile(*ca)
		if err != nil || !roots.AppendCertsFromPEM(pem) {
			fmt.Fprintln(os.Stderr, "sertifikat tidak terbaca:", *ca)
			os.Exit(2)
		}
	}
	s := &Site{Base: base, Staging: *staging, Client: &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots}},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}}}
	if failed := Run(s, os.Stdout); failed > 0 {
		os.Exit(1)
	}
}

// Run menjalankan semua pemeriksaan dan mengembalikan jumlah yang gagal.
func Run(s *Site, w io.Writer) (failed int) {
	for _, c := range checks {
		note, err := c.Run(s)
		mark := "ok   "
		if err != nil {
			mark, note = "GAGAL", err.Error()
			failed++
		}
		fmt.Fprintf(w, "%s %-22s %s\n", mark, c.Name,
			strings.ReplaceAll(note, "\n", " "))
	}
	fmt.Fprintf(w, "%d dari %d gagal\n", failed, len(checks))
	return failed
}
