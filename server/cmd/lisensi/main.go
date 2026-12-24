// lisensi membaca SBOM CycloneDX dan membandingkan lisensi setiap
// komponen dengan daftar yang diizinkan.
//
//	syft dir:. -o cyclonedx-json | go run ./cmd/lisensi lisensi.json
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// BOM adalah bagian CycloneDX yang kita perlukan.
type BOM struct {
	Components []struct {
		Type, Name, Version, PURL string
		Licenses                  []struct {
			Expression string // mis. "MIT OR Apache-2.0"
			License    struct{ ID, Name string }
		}
	}
}

// Policy: lisensi yang diizinkan, dan komponen yang sudah dibaca dan
// disetujui orang, beserta lisensi yang ditemukannya.
type Policy struct {
	Allow    []string
	Reviewed map[string]string // nama -> lisensi
}

// Allowed memeriksa satu ekspresi SPDX sederhana. Dengan OR, kita
// boleh memilih; dengan AND, semuanya harus diizinkan.
func (p Policy) Allowed(expr string) bool {
	expr = strings.Trim(expr, "()")
	if a, b, ok := strings.Cut(expr, " OR "); ok {
		return p.Allowed(a) || p.Allowed(b)
	}
	if a, b, ok := strings.Cut(expr, " AND "); ok {
		return p.Allowed(a) && p.Allowed(b)
	}
	return slices.Contains(p.Allow, expr)
}

// Check menghitung komponen per lisensi dan mengumpulkan yang ditolak.
func Check(b BOM, p Policy) (count map[string]int, bad []string) {
	count = map[string]int{}
	seen := map[string]bool{}
	for _, c := range b.Components {
		if c.PURL == "" || seen[c.PURL] {
			continue // berkas, bukan paket; atau sudah dihitung
		}
		seen[c.PURL] = true
		var ids []string
		for _, l := range c.Licenses {
			ids = append(ids, l.Expression+l.License.ID+l.License.Name)
		}
		expr := strings.Join(ids, " AND ")
		if expr == "" {
			expr = "tidak diketahui"
		}
		found, reviewed := p.Reviewed[c.Name]
		if reviewed {
			expr = found
		}
		count[expr]++
		if !reviewed && !p.Allowed(expr) {
			bad = append(bad, fmt.Sprintf("%s %s: %s", c.Name,
				c.Version, expr))
		}
	}
	slices.Sort(bad)
	return count, bad
}

func main() {
	var bom BOM
	var policy Policy
	if err := load(os.Stdin, &bom); err != nil {
		fail(err)
	}
	f, err := os.Open(os.Args[len(os.Args)-1])
	if err != nil {
		fail(err)
	}
	if err := load(f, &policy); err != nil {
		fail(err)
	}
	count, bad := Check(bom, policy)
	for _, id := range slices.Sorted(maps.Keys(count)) {
		fmt.Printf("%4d  %s\n", count[id], id)
	}
	for _, line := range bad {
		fmt.Println("DITOLAK", line)
	}
	if len(bad) > 0 || len(count) == 0 {
		os.Exit(1) // SBOM kosong juga gagal: tidak ada yang diperiksa
	}
}

func load(r io.Reader, v any) error { return json.NewDecoder(r).Decode(v) }

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lisensi:", err)
	os.Exit(2)
}
