package web

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"tiketkampus/internal/privacy"
)

// fakePrivacy: SQL-nya diuji di paket privacy; di sini hanya lapisan HTTP.
type fakePrivacy struct{ granted bool }

func (f *fakePrivacy) Newsletter(context.Context, int) (privacy.Consent,
	error) {
	return privacy.Consent{Purpose: "newsletter", Granted: f.granted,
		Notice: privacy.Notice}, nil
}

func (f *fakePrivacy) SetNewsletter(ctx context.Context, id int,
	granted bool, notice string) (privacy.Consent, error) {
	if granted && notice != privacy.Notice {
		return privacy.Consent{}, privacy.ErrNotice
	}
	f.granted = granted
	return f.Newsletter(ctx, id)
}

func (f *fakePrivacy) Withdraw(_ context.Context, id string) error {
	if id != "izin-rina" {
		return privacy.ErrNoConsent
	}
	f.granted = false
	return nil
}

func (f *fakePrivacy) Export(context.Context, int) (json.RawMessage,
	error) {
	return json.RawMessage(`{"generated_at":"2027-01-01T00:00:00Z",
		"notice":"2026-12-24","account":{"id":4,"email":"rina@mhs.example",
		"name":"Rina","role":"attendee"},"consents":[],"orders":[],
		"order_requests":[],"reminders":{},"questions":[],
		"events":[]}`), nil
}

func (f *fakePrivacy) Erase(_ context.Context, userID int) error {
	if userID == 1 {
		return privacy.ErrOwnsEvents
	}
	return nil
}

// TestPrivacyRights: kata sandi diminta lagi, dan tebakan lewat sesi yang
// dicuri ikut dibatasi.
func TestPrivacyRights(t *testing.T) {
	h := newTestApp(t)
	rina := login(t, h, "rina@mhs.example")
	right, wrong := `{"password":"`+pw+`"}`, `{"password":"tebakan"}`
	const me = "/api/v1/users/me"
	for _, tc := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", me + "/export", right, 200},
		{"POST", me + "/export", wrong, 422},
		{"POST", me + "/erasure", wrong, 422},
		{"PATCH", me, `{"name":"Rina W."}`, 200},
		{"PATCH", me, `{"name":" "}`, 422},
		{"GET", me + "/consents/newsletter", "", 200},
		{"PUT", me + "/consents/newsletter", `{}`, 422},
		{"PUT", me + "/consents/newsletter",
			`{"granted":true,"notice":"2020-01-01"}`, 409},
		{"PUT", me + "/consents/newsletter",
			`{"granted":true,"notice":"` + privacy.Notice + `"}`, 200},
		{"PUT", me + "/consents/newsletter", `{"granted":false}`, 200},
		{"POST", me + "/erasure", right, 200},
	} {
		var kind []string
		if tc.method == "PATCH" {
			kind = []string{"Content-Type: application/merge-patch+json"}
		}
		rec := do(h, tc.method, tc.path, tc.body, rina, kind...)
		if rec.Code != tc.want {
			t.Errorf("%s %s %s: %d %s", tc.method, tc.path, tc.body,
				rec.Code, rec.Body)
		}
	}
	for range 5 {
		do(h, "POST", me+"/erasure", wrong, rina)
	}
	if rec := do(h, "POST", me+"/erasure", right, rina); rec.Code != 429 {
		t.Errorf("sesudah lima tebakan: %d", rec.Code)
	}
	hmif := login(t, h, "panitia@hmif.example")
	if rec := do(h, "POST", me+"/erasure", right, hmif); rec.Code != 409 {
		t.Errorf("pemilik acara: %d", rec.Code)
	}
}

// TestPrivacyPages: pemberitahuan memuat setiap masa simpan, dan membuka
// tautan berhenti (GET) belum mengubah apa pun.
func TestPrivacyPages(t *testing.T) {
	f := &fakePrivacy{granted: true}
	h := newTestApp(t, func(a *App) { a.Privacy = f })
	body := do(h, "GET", "/privasi", "", nil).Body.String()
	for _, r := range privacy.Rules {
		contains(t, "privasi", body, "<dt>"+r.Data+"</dt><dd>"+r.Keep)
	}
	contains(t, "privasi", body, "mailto:privasi@kampus.example")
	contains(t, "beranda", do(h, "GET", "/", "", nil).Body.String(),
		`<a href="/privasi">`)

	do(h, "GET", "/berhenti/izin-rina", "", nil)
	if !f.granted {
		t.Error("GET menarik persetujuan")
	}
	// Tombol di aplikasi email (RFC 8058): tanpa cookie, tanpa Origin.
	rec := do(h, "POST", "/berhenti/izin-rina",
		"List-Unsubscribe=One-Click", nil,
		"Content-Type: application/x-www-form-urlencoded")
	if rec.Code != 200 || f.granted {
		t.Errorf("POST: %d, masih berlangganan: %v", rec.Code, f.granted)
	}
	if rec := do(h, "POST", "/berhenti/lain", "", nil); rec.Code != 404 ||
		!strings.Contains(rec.Body.String(), "tidak dikenal") {
		t.Errorf("tautan asing: %d", rec.Code)
	}
}
