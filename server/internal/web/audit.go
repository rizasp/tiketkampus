package web

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strings"

	"tiketkampus/internal/observe"
)

// security mencatat satu kejadian keamanan. Namanya mengikuti OWASP
// Logging Vocabulary, sehingga dapat dicari dan dihitung mesin. Kata
// sandi, cookie, dan email tidak pernah ikut.
func (a *App) security(r *http.Request, name string, args ...any) {
	all := []any{"event", name, "ip", a.clientIP(r), "path", r.URL.Path}
	observe.Security.WithLabelValues(name).Inc()
	if u, ok := currentUser(r); ok {
		all = append(all, "user", u.ID)
	}
	level := slog.LevelWarn
	if name == "authn_login_success" || name == "user_created" {
		level = slog.LevelInfo
	}
	a.Log.Log(r.Context(), level, "keamanan", append(all, args...)...)
}

var accountKey = func() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}()

// account mengganti email dengan nama samaran. Percobaan ke akun yang
// sama terlihat sama selama program berjalan, tetapi emailnya tidak
// dapat dibaca dari log. Orang juga sering keliru mengetik kata sandi
// di kolom email.
func account(email string) string {
	mac := hmac.New(sha256.New, accountKey)
	mac.Write([]byte(strings.ToLower(strings.TrimSpace(email))))
	return hex.EncodeToString(mac.Sum(nil)[:4])
}
