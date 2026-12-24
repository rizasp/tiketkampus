package outbound

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPublic(t *testing.T) {
	for ip, want := range map[string]bool{
		"8.8.8.8": true, "2606:4700::1111": true,
		"127.0.0.1": false, "::1": false, "0.0.0.0": false,
		"10.0.0.5": false, "172.16.3.4": false, "192.168.1.1": false,
		"169.254.169.254": false, "fd00::1": false, "fe80::1": false,
		"100.64.0.9": false, "::ffff:127.0.0.1": false,
		"64:ff9b::7f00:1": false,
	} {
		if got := Public(netip.MustParseAddr(ip)); got != want {
			t.Errorf("Public(%s) = %v", ip, got)
		}
	}
}

// TestClient: nama yang ditunjuk DNS ke jaringan dalam juga ditolak.
func TestClient(t *testing.T) {
	inside := httptest.NewServer(http.NotFoundHandler())
	defer inside.Close()
	at := strings.Replace(inside.URL, "127.0.0.1", "localhost", 1)
	res, err := NewClient(time.Second).Get(at)
	if err == nil {
		res.Body.Close()
		t.Fatalf("%s dapat dihubungi", at)
	}
	if !strings.Contains(err.Error(), "bukan internet umum") {
		t.Errorf("err = %v", err)
	}
}
