package web

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tiketkampus/internal/auth"
)

// cookieName: awalan __Host- membuat browser hanya menerima cookie
// ini bila Secure, Path=/, dan tanpa Domain. Awalan itu tidak dapat
// dipakai di http://localhost tanpa Secure, jadi saat pengembangan
// namanya cukup "sesi".
func (a *App) cookieName() string { return a.hostCookie("sesi") }

// deviceName: cookie perangkat menandai browser yang pernah berhasil
// masuk (Subbab 19.7). Ia tidak memberi akses apa pun.
func (a *App) deviceName() string { return a.hostCookie("perangkat") }

func (a *App) hostCookie(name string) string {
	if a.SecureCookie {
		return "__Host-" + name
	}
	return name
}

func (a *App) setCookie(w http.ResponseWriter, name, value string,
	age time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   int(age.Seconds()),
		HttpOnly: true,
		Secure:   a.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *App) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: a.cookieName(), Path: "/",
		MaxAge: -1, HttpOnly: true, Secure: a.SecureCookie,
		SameSite: http.SameSiteLaxMode})
}

// cachePublic menandai halaman yang sama untuk semua orang. Selama 10
// detik salinannya dipakai begitu saja. Selama 50 detik berikutnya ia
// masih dipakai, sambil diperbarui di latar.
func cachePublic(w http.ResponseWriter) {
	cacheControl(w, "public, max-age=10, stale-while-revalidate=50")
}

// cacheControl memasang aturan untuk respons yang boleh disimpan cache
// bersama. Header milik satu orang dibuang: loadUser menghapus cookie
// basi lewat Set-Cookie, dan cache yang menyimpannya akan mengeluarkan
// semua pengunjung lain.
func cacheControl(w http.ResponseWriter, rule string) {
	w.Header().Del("Set-Cookie")
	w.Header().Del("X-Request-Id")
	w.Header().Set("Cache-Control", rule)
}

// loadUser membaca cookie sesi di setiap request. Bila sesi sah,
// pengguna disimpan di context; bila tidak, request tetap diteruskan
// sebagai tamu. Keputusan "boleh atau tidak" ada di requireUser dan
// requireRole.
func (a *App) loadUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(a.cookieName())
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		u, err := a.Auth.Authenticate(r.Context(), c.Value)
		switch {
		case err == nil:
			r = r.WithContext(auth.WithUser(r.Context(), u))
		case errors.Is(err, auth.ErrNoSession):
			a.clearSessionCookie(w) // cookie basi: hapus di browser
		default:
			a.serverError(w, r, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func currentUser(r *http.Request) (auth.User, bool) {
	return auth.UserFrom(r.Context())
}

// userHandler adalah handler yang membutuhkan pengguna yang masuk.
type userHandler func(http.ResponseWriter, *http.Request, auth.User)

// requireUser menjawab 401 bila belum ada sesi yang sah.
func (a *App) requireUser(h userHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, ok := currentUser(r)
		if !ok {
			unauthorized(w, r, "Silakan masuk terlebih dahulu.")
			return
		}
		h(w, r, u)
	}
}

// requireRole menjawab 403 bila peran pengguna tidak termasuk roles.
func (a *App) requireRole(h userHandler,
	roles ...auth.Role) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request,
		u auth.User) {
		for _, role := range roles {
			if u.Role == role {
				h(w, r, u)
				return
			}
		}
		a.security(r, "authz_fail")
		writeProblem(w, r, pForbidden, "Peran tidak mencukupi.")
	})
}

// unauthorized mengirim 401. RFC 9110 mewajibkan header
// WWW-Authenticate; skema "Cookie" tidak terdaftar di IANA, tetapi
// memberi tahu klien bahwa kredensialnya adalah cookie sesi.
func unauthorized(w http.ResponseWriter, r *http.Request, detail string) {
	w.Header().Set("WWW-Authenticate", `Cookie realm="TiketKampus"`)
	writeProblem(w, r, pUnauthenticated, detail)
}

func (a *App) apiRegister(w http.ResponseWriter, r *http.Request) {
	var in auth.RegisterInput
	if !decodeJSON(w, r, &in, "") {
		return
	}
	u, err := a.Auth.Register(r.Context(), in)
	var verr auth.ValidationError
	switch {
	case err == nil:
		a.security(r, "user_created", "user", u.ID)
		writeJSON(w, http.StatusCreated, u)
	case errors.As(err, &verr):
		writeValidation(w, r, verr)
	case errors.Is(err, auth.ErrEmailTaken):
		writeProblem(w, r, pEmailTaken, "")
	default:
		a.serverError(w, r, err)
	}
}

func (a *App) apiLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	try := auth.Attempt{Email: in.Email, Password: in.Password,
		IP: a.clientIP(r)}
	if c, err := r.Cookie(a.deviceName()); err == nil {
		try.Device = c.Value
	}
	got, err := a.Auth.Login(r.Context(), try)
	var locked auth.Locked
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		a.security(r, "authn_login_fail", "account", account(in.Email))
		unauthorized(w, r, "Email atau kata sandi salah.")
		return
	case errors.As(err, &locked):
		a.security(r, "authn_login_lock", "account", account(in.Email))
		secs := int(locked.Wait.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeProblem(w, r, pRateLimited,
			"Terlalu banyak percobaan login; coba lagi nanti.")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	a.security(r, "authn_login_success", "user", got.User.ID,
		"new_device", got.Device != "")
	// Sesi lama di browser ini (bila ada) diakhiri: setiap login
	// selalu menghasilkan token baru.
	if c, err := r.Cookie(a.cookieName()); err == nil {
		if err := a.Auth.Logout(r.Context(), c.Value); err != nil {
			a.Log.WarnContext(r.Context(),
				"sesi lama belum terhapus", "err", err)
		}
	}
	a.setCookie(w, a.cookieName(), got.Token, auth.AbsoluteTimeout)
	if got.Device != "" {
		a.setCookie(w, a.deviceName(), got.Device, auth.DeviceLifetime)
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, got.User)
}

func (a *App) apiLogout(w http.ResponseWriter, r *http.Request,
	_ auth.User) {
	c, _ := r.Cookie(a.cookieName()) // pasti ada: lolos requireUser
	if err := a.Auth.Logout(r.Context(), c.Value); err != nil {
		a.serverError(w, r, err)
		return
	}
	a.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) apiMe(w http.ResponseWriter, r *http.Request, u auth.User) {
	w.Header().Set("Cache-Control", "no-store") // data pribadi
	writeJSON(w, http.StatusOK, u)
}

// clientIP mengembalikan alamat klien. Tanpa proxy, itu lawan bicara
// TCP-nya. Di belakang proxy, lawan bicaranya selalu proxy, dan alamat
// klien ada di X-Forwarded-For. Hanya isian terakhir yang dipercaya:
// itulah yang ditulis proxy kita, sisanya dapat dikarang pengirim.
func (a *App) clientIP(r *http.Request) string {
	if v := r.Header.Values("X-Forwarded-For"); a.BehindProxy && len(v) > 0 {
		all := strings.Split(v[len(v)-1], ",")
		return strings.TrimSpace(all[len(all)-1])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
