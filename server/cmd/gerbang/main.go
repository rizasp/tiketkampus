// gerbang adalah gerbang pembayaran tiruan untuk pengembangan. Ia
// meniru sifat gerbang sungguhan yang paling sering menjebak: kabarnya
// datang terpisah dari pembeli, dapat terlambat, dan dapat berulang.
//
//	TIKET_PAYMENT_SECRET=... go run ./cmd/gerbang
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"flag"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"tiketkampus/internal/payment"
)

var (
	addr = flag.String("addr", "127.0.0.1:8090", "alamat dengar")
	hook = flag.String("webhook",
		"http://localhost:8080/api/v1/payments/webhook",
		"penerima kabar pembayaran")
	late = flag.Duration("lambat", time.Second, "jeda sebelum kabar pertama")
)

var page = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html lang="id">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>Bayar pesanan #{{.Order}}</title>
<style>
	body { font: 1.125rem/1.5 system-ui; max-width: 24rem;
		margin: 3rem auto; padding: 0 1rem; }
	button { font: inherit; padding: .75rem 1.5rem; }
</style>
<h1>Gerbang tiruan</h1>
<p>Pesanan #{{.Order}}, Rp{{.Amount}}. Tidak ada uang sungguhan.</p>
<form method="post"><button>Bayar</button></form>
<p><a href="{{.Back}}">Kembali tanpa membayar</a></p>
</html>`))

func main() {
	flag.Parse()
	cfg := payment.Config{Secret: os.Getenv("TIKET_PAYMENT_SECRET")}
	if cfg.Secret == "" {
		log.Fatal("TIKET_PAYMENT_SECRET kosong")
	}
	http.HandleFunc("/bayar", func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		if !cfg.ValidPage(r.URL.Query()) {
			http.Error(w, "tautan ini diubah", http.StatusForbidden)
			return
		}
		if r.Method != "POST" {
			page.Execute(w, map[string]string{"Order": q.Get("order"),
				"Amount": q.Get("amount"), "Back": q.Get("back")})
			return
		}
		id := "pay_" + rand.Text()
		go notify(cfg, id, q)
		http.Redirect(w, r, q.Get("back"), http.StatusSeeOther)
	})
	log.Printf("gerbang tiruan di http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}

// notify mengirim kabar sampai dijawab 2xx, dengan jeda yang berlipat
// dua, lalu sengaja mengirimnya sekali lagi.
func notify(cfg payment.Config, id string, q url.Values) {
	order, _ := strconv.Atoi(q.Get("order"))
	amount, _ := strconv.Atoi(q.Get("amount"))
	body, _ := json.Marshal(map[string]any{
		"type":      "payment.succeeded",
		"timestamp": time.Now().Format(time.RFC3339),
		"data":      map[string]int{"order_id": order, "amount": amount},
	})
	time.Sleep(*late)
	client := http.Client{Timeout: 15 * time.Second}
	accepted := 0
	for wait := time.Second; accepted < 2; {
		req, _ := http.NewRequest("POST", *hook, bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		cfg.Sign(req.Header, id, body, time.Now())
		status := "tidak terjawab"
		if res, err := client.Do(req); err == nil {
			res.Body.Close()
			status = res.Status
			if res.StatusCode < 300 {
				accepted++
				log.Printf("%s pesanan %d: %s", id, order, status)
				continue
			}
		}
		log.Printf("%s pesanan %d: %s, ulangi %v lagi", id, order, status,
			wait)
		time.Sleep(wait)
		if wait *= 2; wait > time.Hour {
			return
		}
	}
}
