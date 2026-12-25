package main

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

var checks = []Check{
	{"HTTP dialihkan", redirect},
	{"sertifikat", certificate},
	{"header keamanan", headers},
	{"versi", version},
	{"waktu jawab", speed},
	{"daftar acara", events},
	{"pintu dalam tertutup", internal},
	{"izin mesin pencari", index},
	{"sitemap dan halaman", pages},
	{"alamat pengaduan", contacts},
}

func redirect(s *Site) (string, error) {
	u := *s.Base
	u.Scheme, u.Path = "http", "/events/1"
	p, err := s.get(u.String())
	if err != nil {
		return "", err
	}
	u.Scheme = "https"
	if to := p.Header.Get("Location"); p.Status != 301 && p.Status != 308 ||
		to != u.String() {
		return "", fmt.Errorf("%d ke %q", p.Status, to)
	}
	return fmt.Sprint(p.Status), nil
}

// certificate gagal bila sisa umurnya kurang dari seperenam. Pembaruan
// otomatis berjalan pada sepertiga terakhir, jadi pada titik ini ia
// sudah berkali-kali gagal. Angkanya tetap benar ketika umur sertifikat
// dipersingkat (Subbab 2.5).
func certificate(s *Site) (string, error) {
	p, err := s.get("/healthz")
	if err != nil {
		return "", err
	}
	c := p.TLS.PeerCertificates[0]
	left, life := time.Until(c.NotAfter), c.NotAfter.Sub(c.NotBefore)
	note := fmt.Sprintf("dari %s, sisa %d dari %d hari",
		c.Issuer.CommonName, int(left.Hours()/24), int(life.Hours()/24+.5))
	if left < life/6 {
		return "", errors.New(note)
	}
	return note, nil
}

func headers(s *Site) (string, error) {
	p, err := s.get("/")
	if err != nil {
		return "", err
	}
	var missing []string
	for _, h := range []string{"Strict-Transport-Security",
		"Content-Security-Policy", "X-Content-Type-Options"} {
		if p.Header.Get(h) == "" {
			missing = append(missing, h)
		}
	}
	if missing != nil {
		return "", fmt.Errorf("tidak ada: %s", strings.Join(missing, ", "))
	}
	return "HSTS, CSP, nosniff", nil
}

func version(s *Site) (string, error) {
	p, err := s.get("/version")
	var v struct{ Commit string }
	if err == nil {
		err = json.Unmarshal([]byte(p.Body), &v)
	}
	if err == nil && (v.Commit == "" || v.Commit == "dev") {
		err = errors.New("image tidak dibangun oleh pipeline")
	}
	return v.Commit, err
}

func speed(s *Site) (string, error) {
	var took []time.Duration
	for range 5 {
		start := time.Now()
		if _, err := s.get("/"); err != nil {
			return "", err
		}
		took = append(took, time.Since(start))
	}
	slices.Sort(took)
	note := fmt.Sprintf("beranda %d ms", took[2].Milliseconds())
	if took[2] > 800*time.Millisecond {
		return "", errors.New(note)
	}
	return note, nil
}

func events(s *Site) (string, error) {
	p, err := s.get("/api/v1/events?limit=100")
	var list struct{ Items []json.RawMessage }
	if err == nil {
		err = json.Unmarshal([]byte(p.Body), &list)
	}
	if err == nil && len(list.Items) == 0 {
		err = errors.New("tidak ada acara yang dijual")
	}
	return fmt.Sprintf("%d acara", len(list.Items)), err
}

// internal: yang hanya untuk kita tidak boleh terjawab dari luar.
func internal(s *Site) (string, error) {
	paths := []string{"/metrics", "/debug/pprof/", "/.env", "/.git/config"}
	for _, path := range paths {
		p, err := s.get(path)
		if err != nil {
			return "", err
		}
		if p.Status != 404 {
			return "", fmt.Errorf("%s menjawab %d", path, p.Status)
		}
	}
	return strings.Join(paths, " "), nil
}

func index(s *Site) (string, error) {
	p, err := s.get("/")
	if err != nil {
		return "", err
	}
	hidden := strings.Contains(p.Header.Get("X-Robots-Tag"), "noindex")
	switch {
	case s.Staging && !hidden:
		return "", errors.New("staging dapat muncul di pencarian")
	case !s.Staging && hidden:
		return "", errors.New("noindex di produksi: TIKET_INDEX kosong?")
	case hidden:
		return "tersembunyi, seperti seharusnya", nil
	}
	return "boleh muncul", nil
}

var (
	title     = regexp.MustCompile(`(?s)<title>(.*?)</title>`)
	canonical = regexp.MustCompile(`<link rel="canonical" href="([^"]+)"`)
	summary   = regexp.MustCompile(`<meta name="description"\s+content="[^"]`)
	jsonld    = regexp.MustCompile(
		`(?s)<script type="application/ld\+json">(.*?)</script>`)
)

// pages membuka setiap alamat di sitemap.
func pages(s *Site) (string, error) {
	p, err := s.get("/sitemap.xml")
	if err != nil {
		return "", err
	}
	var doc struct {
		URLs []string `xml:"url>loc"`
	}
	if err := xml.Unmarshal([]byte(p.Body), &doc); err != nil {
		return "", err
	}
	if len(doc.URLs) == 0 {
		return "", errors.New("sitemap kosong")
	}
	seen := map[string]string{}
	for _, u := range doc.URLs[:min(len(doc.URLs), 100)] {
		p, err := s.get(u)
		if err != nil {
			return "", err
		}
		if err := page(p, u); err != nil {
			return "", fmt.Errorf("%s: %w", u, err)
		}
		t := title.FindStringSubmatch(p.Body)[1]
		if other, ok := seen[t]; ok {
			return "", fmt.Errorf("judul %s sama dengan %s", u, other)
		}
		seen[t] = u
	}
	return fmt.Sprintf("%d halaman", len(seen)), nil
}

func page(p Page, address string) error {
	m := canonical.FindStringSubmatch(p.Body)
	switch {
	case p.Status != 200:
		return fmt.Errorf("status %d", p.Status)
	case m == nil || m[1] != address:
		return fmt.Errorf("canonical %q", m)
	case !title.MatchString(p.Body):
		return errors.New("tidak ada <title>")
	}
	if u, _ := url.Parse(address); !strings.HasPrefix(u.Path, "/events/") {
		return nil
	}
	if !summary.MatchString(p.Body) {
		return errors.New("tidak ada description")
	}
	var ld struct {
		Name, StartDate string
		Location        struct{ Name, Address string }
	}
	m = jsonld.FindStringSubmatch(p.Body)
	if m == nil {
		return errors.New("tidak ada JSON-LD")
	}
	if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
		return fmt.Errorf("JSON-LD: %w", err)
	}
	if _, err := time.Parse(time.RFC3339, ld.StartDate); err != nil ||
		ld.Name == "" || ld.Location.Name == "" ||
		ld.Location.Address == "" {
		return errors.New("JSON-LD: nama, waktu, dan tempat wajib")
	}
	return nil
}

// contacts: alamat contoh yang lupa diganti berarti laporan kebocoran
// data tidak sampai kepada siapa pun.
func contacts(s *Site) (string, error) {
	for _, path := range []string{"/.well-known/security.txt", "/privasi"} {
		p, err := s.get(path)
		if err != nil {
			return "", err
		}
		if p.Status != 200 {
			return "", fmt.Errorf("%s: status %d", path, p.Status)
		}
		if !strings.Contains(p.Body, "mailto:") {
			return "", fmt.Errorf("%s: tidak ada alamat", path)
		}
		if strings.Contains(p.Body, "@kampus.example") &&
			!strings.HasSuffix(s.Base.Hostname(), ".example") {
			return "", fmt.Errorf("%s masih memakai alamat contoh", path)
		}
	}
	return "security.txt dan /privasi", nil
}
