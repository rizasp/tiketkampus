// Package outbound menyediakan klien HTTP untuk alamat yang berasal dari
// luar program. Alamat jaringan dalam tidak dapat dihubungi (Bab 19).
package outbound

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// reserved adalah blok khusus yang tidak dikenali method netip.Addr.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // IPv4 di dalam IPv6
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

// Public melaporkan apakah ip berada di internet umum. Loopback,
// link-local (termasuk 169.254.169.254 milik penyedia cloud), dan
// multicast tersaring oleh IsGlobalUnicast.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap() // ::ffff:127.0.0.1 adalah 127.0.0.1
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// NewClient membuat klien yang memeriksa alamat IP tepat sebelum
// menyambung, sesudah DNS menjawab. Pengalihan tidak diikuti.
func NewClient(timeout time.Duration) *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, ControlContext: control}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{DialContext: d.DialContext,
			ForceAttemptHTTP2: true, MaxIdleConns: 20,
			IdleConnTimeout:     time.Minute,
			TLSHandshakeTimeout: 5 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func control(_ context.Context, _, address string,
	_ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil {
		return err
	}
	if !Public(at.Addr()) {
		return fmt.Errorf("alamat %s bukan internet umum", at.Addr())
	}
	return nil
}
