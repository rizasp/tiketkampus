// penonton membuka banyak halaman acara sekaligus, dalam arti yang
// membebani server: satu koneksi siaran stok (SSE) untuk setiap orang.
//
//	go run ./cmd/penonton -n 3000 -event 2 -lama 60s
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	base := flag.String("url", "http://localhost:8080", "alamat server")
	n := flag.Int("n", 3000, "jumlah penonton")
	event := flag.Int("event", 2, "ID acara")
	long := flag.Duration("lama", 60*time.Second, "lama menonton")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *long)
	defer cancel()
	url := fmt.Sprintf("%s/api/v1/events/%d/ticket-types/stream",
		*base, *event)
	client := &http.Client{Transport: &http.Transport{
		MaxIdleConns: -1}}
	var open, refused, messages atomic.Int64
	var wg sync.WaitGroup
	for range *n {
		wg.Go(func() {
			req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
			res, err := client.Do(req)
			if err != nil {
				refused.Add(1)
				return
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				refused.Add(1)
				return
			}
			open.Add(1)
			lines := bufio.NewScanner(res.Body)
			for lines.Scan() {
				if strings.HasPrefix(lines.Text(), "data:") {
					messages.Add(1)
				}
			}
		})
	}
	wg.Wait()
	fmt.Printf("%d tersambung, %d ditolak, %d pesan (%.0f per detik)\n",
		open.Load(), refused.Load(), messages.Load(),
		float64(messages.Load())/long.Seconds())
}
