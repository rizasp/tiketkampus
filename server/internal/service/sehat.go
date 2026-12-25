package service

import (
	"fmt"
	"net"
	"net/http"
	"time"
)

// Healthy dipakai pemeriksa kesehatan container. Image-nya tidak berisi
// shell atau curl, jadi program ini bertanya kepada dirinya sendiri.
func Healthy(addr string) error {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	client := http.Client{Timeout: 2 * time.Second}
	res, err := client.Get("http://localhost:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("healthz menjawab %s", res.Status)
	}
	return nil
}
