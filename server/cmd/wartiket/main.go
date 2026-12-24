// wartiket menyimulasikan "war tiket": banyak pembeli memesan jenis
// tiket yang sama pada saat bersamaan lewat API TiketKampus. Sejak
// Bab 9 setiap pembeli harus punya akun dan sesi, jadi program ini
// mendaftarkan dan memasukkan semua pembeli lebih dulu.
//
//	go run ./cmd/wartiket -n 500 -type 5
//
// Sejak Bab 19 pendaftaran dibatasi per alamat IP. Untuk simulasi ini,
// nyalakan server dengan TIKET_RATE_LIMIT=1000.
//
// Bila jenis tiketnya dijual lewat antrean (Bab 15), setiap pembeli
// mengikuti gilirannya sampai mendapat hasil.
package main

import (
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

var base = flag.String("url", "http://localhost:8080", "alamat server")

func post(c *http.Client, path, body string) (int, error) {
	res, err := c.Post(*base+path, "application/json",
		strings.NewReader(body))
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}

// buyer mendaftarkan (bila belum ada) dan memasukkan pembeli ke-i.
// Cookie sesinya tersimpan di cookie jar klien yang dikembalikan.
func buyer(i int, run string) (*http.Client, error) {
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 30 * time.Second}
	email := fmt.Sprintf("pembeli%d-%s@mhs.example", i, run)
	cred := fmt.Sprintf(`{"email":%q,"password":"kata sandi war tiket"`,
		email)
	// Kode 409 (sudah terdaftar) diabaikan: login di bawah menentukan.
	_, err := post(c, "/api/v1/users", cred+`,"name":"Pembeli"}`)
	if err != nil {
		return nil, err
	}
	code, err := post(c, "/api/v1/sessions", cred+"}")
	if err == nil && code != http.StatusCreated {
		err = fmt.Errorf("login %s: kode %d", email, code)
	}
	return c, err
}

// order mengirim satu pesanan. Bila dijawab 202, place berisi alamat
// tempatnya di antrean.
func order(c *http.Client, body string) (status, place string) {
	req, _ := http.NewRequest("POST", *base+"/api/v1/orders",
		strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", `"`+rand.Text()+`"`)
	req.Header.Set("Prefer", "respond-async")
	res, err := c.Do(req)
	if err != nil {
		return "kesalahan jaringan", ""
	}
	res.Body.Close()
	if res.StatusCode == http.StatusAccepted {
		place = res.Header.Get("Location")
	}
	return res.Status, place
}

// follow bertanya sesuai Retry-After sampai ada hasilnya.
func follow(c *http.Client, place string) string {
	for {
		time.Sleep(time.Second)
		res, err := c.Get(*base + place)
		if err != nil {
			return "kesalahan jaringan"
		}
		var q struct{ State, Problem string }
		err = json.NewDecoder(res.Body).Decode(&q)
		res.Body.Close()
		if err != nil || q.State != "queued" {
			return strings.TrimSpace(q.State + " " + q.Problem)
		}
		wait, _ := strconv.Atoi(res.Header.Get("Retry-After"))
		time.Sleep(time.Duration(wait-1) * time.Second)
	}
}

func main() {
	n := flag.Int("n", 200, "jumlah pembeli")
	typeID := flag.Int("type", 5, "ID jenis tiket")
	flag.Parse()

	// Tahap 1: siapkan pembeli, delapan sekaligus. Hashing kata sandi
	// sengaja lambat, jadi tahap ini memakan beberapa detik.
	run := time.Now().Format("150405")
	clients := make([]*http.Client, *n)
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	t0 := time.Now()
	for i := range *n {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			c, err := buyer(i, run)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			clients[i] = c
		})
	}
	wg.Wait()
	fmt.Printf("%d pembeli siap dalam %v\n", *n,
		time.Since(t0).Round(time.Millisecond))

	// Tahap 2: semua pembeli memesan pada saat yang sama.
	var mu sync.Mutex
	codes := map[string]int{}
	var lat []time.Duration
	start := make(chan struct{})
	body := fmt.Sprintf(`{"ticket_type_id":%d,"quantity":1}`, *typeID)
	for _, c := range clients {
		wg.Go(func() {
			<-start
			t0 := time.Now()
			key, place := order(c, body)
			d := time.Since(t0)
			result := ""
			if place != "" { // 202: ikuti tempatnya di antrean
				result = follow(c, place)
			}
			mu.Lock()
			defer mu.Unlock()
			codes[key]++
			lat = append(lat, d)
			if result != "" {
				codes["  antrean: "+result]++
			}
		})
	}
	t0 = time.Now()
	close(start)
	wg.Wait()
	total := time.Since(t0)

	keys := make([]string, 0, len(codes))
	for k := range codes {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		fmt.Printf("%-26s %5d\n", k, codes[k])
	}
	slices.Sort(lat)
	fmt.Printf("waktu total %v; latensi p50 %v, p99 %v\n",
		total.Round(time.Millisecond),
		lat[len(lat)/2].Round(time.Millisecond),
		lat[len(lat)*99/100].Round(time.Millisecond))
}
