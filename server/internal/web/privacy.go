package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/privacy"
)

// PrivacyStore dipenuhi *privacy.Service.
type PrivacyStore interface {
	Newsletter(ctx context.Context, userID int) (privacy.Consent, error)
	SetNewsletter(ctx context.Context, userID int, granted bool,
		notice string) (privacy.Consent, error)
	Withdraw(ctx context.Context, id string) error
	Export(ctx context.Context, userID int) (json.RawMessage, error)
	Erase(ctx context.Context, userID int) error
}

// confirmed meminta kata sandi di badan request sebelum menjalankan h.
func (a *App) confirmed(h userHandler) userHandler {
	return func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in struct {
			Password string `json:"password"`
		}
		if !decodeJSON(w, r, &in, "") {
			return
		}
		err := a.Auth.Confirm(r.Context(), u, in.Password)
		var locked auth.Locked
		switch {
		case err == nil:
			h(w, r, u)
		case errors.Is(err, auth.ErrInvalidCredentials):
			a.security(r, "authn_login_fail", "account", account(u.Email))
			writeValidation(w, r, map[string]string{
				"password": "kata sandi salah"})
		case errors.As(err, &locked):
			a.security(r, "authn_login_lock", "account", account(u.Email))
			w.Header().Set("Retry-After",
				strconv.Itoa(int(locked.Wait.Seconds())+1))
			writeProblem(w, r, pRateLimited, "Terlalu banyak percobaan.")
		default:
			a.serverError(w, r, err)
		}
	}
}

// apiExport: POST /api/v1/users/me/export.
func (a *App) apiExport(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	doc, err := a.Privacy.Export(r.Context(), u.ID)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	a.security(r, "privacy_export")
	w.Header().Set("Content-Disposition",
		`attachment; filename="data-tiketkampus.json"`)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, doc)
}

// apiErase: POST /api/v1/users/me/erasure. Jawabannya adalah
// pemberitahuan yang diminta Pasal 45 UU PDP: sesudah ini tidak ada lagi
// alamat untuk mengirimkannya.
func (a *App) apiErase(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	err := a.Privacy.Erase(r.Context(), u.ID)
	switch {
	case errors.Is(err, privacy.ErrOwnsEvents):
		writeProblem(w, r, pOwnsEvents, "Hubungi "+a.PrivacyContact+
			" untuk memindahkan acaranya lebih dulu.")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	a.security(r, "privacy_erasure")
	a.clearSessionCookie(w)
	a.setCookie(w, a.deviceName(), "", -time.Second)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"erased_at": time.Now().UTC(), "contact": a.PrivacyContact})
}

// apiRename: PATCH /api/v1/users/me, hak memperbaiki data.
func (a *App) apiRename(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	var in struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &in, "application/merge-patch+json") {
		return
	}
	u, err := a.Auth.Rename(r.Context(), u, in.Name)
	var verr auth.ValidationError
	switch {
	case errors.As(err, &verr):
		writeValidation(w, r, verr)
	case err != nil:
		a.serverError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, u)
	}
}

func (a *App) apiGetConsent(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	c, err := a.Privacy.Newsletter(r.Context(), u.ID)
	a.writeConsent(w, r, c, err)
}

func (a *App) apiSetConsent(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	var in struct {
		Granted *bool  `json:"granted"`
		Notice  string `json:"notice"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	if in.Granted == nil { // tidak menjawab bukan jawaban
		writeValidation(w, r, map[string]string{"granted": "wajib diisi"})
		return
	}
	c, err := a.Privacy.SetNewsletter(r.Context(), u.ID, *in.Granted,
		in.Notice)
	a.writeConsent(w, r, c, err)
}

func (a *App) writeConsent(w http.ResponseWriter, r *http.Request,
	c privacy.Consent, err error) {
	switch {
	case errors.Is(err, privacy.ErrNotice):
		writeProblem(w, r, pOldNotice, "Muat ulang halaman, lalu baca lagi.")
	case err != nil:
		a.serverError(w, r, err)
	default:
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, c)
	}
}

// pagePrivacy: GET /privasi. Masa simpannya dibaca dari aturan yang
// dijalankan worker.
func (a *App) pagePrivacy(w http.ResponseWriter, r *http.Request) {
	version, _ := time.Parse(time.DateOnly, privacy.Notice)
	a.render(w, r, http.StatusOK, "privacy.html", map[string]any{
		"Canonical": a.BaseURL + "/privasi", "Rules": privacy.Rules,
		"Version": version, "Contact": a.PrivacyContact,
		"Assistant": a.Assistant != nil})
}

// pageUnsubscribe hanya menampilkan tombol. GET tidak boleh mengubah apa
// pun: pemindai email membuka setiap tautan sebelum penerimanya.
func (a *App) pageUnsubscribe(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	a.render(w, r, http.StatusOK, "unsubscribe.html", false)
}

func (a *App) unsubscribe(w http.ResponseWriter, r *http.Request) {
	err := a.Privacy.Withdraw(r.Context(), r.PathValue("id"))
	switch {
	case errors.Is(err, privacy.ErrNoConsent):
		a.render(w, r, http.StatusNotFound, "error.html",
			"Tautan ini tidak dikenal. Mungkin akunnya sudah dihapus.")
	case err != nil:
		a.Log.ErrorContext(r.Context(), "berhenti berlangganan", "err", err)
		a.render(w, r, http.StatusInternalServerError, "error.html",
			"Belum berhasil. Coba beberapa saat lagi.")
	default:
		a.render(w, r, http.StatusOK, "unsubscribe.html", true)
	}
}
