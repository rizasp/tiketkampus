package web

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/storage"
)

// PosterStore adalah bagian object storage yang dipakai handler.
// Implementasinya storage.S3; test memakai versi palsu.
type PosterStore interface {
	PresignPut(ctx context.Context, key, contentType string, size int64,
		ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string,
		ttl time.Duration) (string, error)
	Stat(ctx context.Context, key string) (storage.Object, error)
	Peek(ctx context.Context, key string, n int64) ([]byte, error)
}

const maxPoster = 2 << 20 // 2 MiB

var posterTypes = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp",
}

// posterStore mengembalikan PosterStore, atau menulis 503 bila fitur
// poster dimatikan (TIKET_S3_BUCKET kosong).
func (a *App) posterStore(w http.ResponseWriter, r *http.Request) bool {
	if a.Posters == nil {
		writeProblem(w, r, pUnavailable,
			"Penyimpanan berkas belum dikonfigurasi.")
		return false
	}
	return true
}

// apiGetPoster mengalihkan browser ke URL poster bertanda tangan yang
// berlaku satu jam. Bucket tetap privat.
func (a *App) apiGetPoster(w http.ResponseWriter, r *http.Request) {
	e, ok := a.loadEvent(w, r)
	if !ok || !a.posterStore(w, r) {
		return
	}
	if e.PosterKey == "" {
		writeProblem(w, r, pNotFound, "Acara ini belum punya poster")
		return
	}
	url, err := a.Posters.PresignGet(r.Context(), e.PosterKey, time.Hour)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	// Browser boleh memakai pengalihan ini 10 menit, jauh sebelum
	// tanda tangan di URL tujuan kedaluwarsa.
	w.Header().Set("Cache-Control", "private, max-age=600")
	http.Redirect(w, r, url, http.StatusFound)
}

// apiPosterUpload memberi penyelenggara URL untuk mengunggah poster
// langsung ke object storage. Berkasnya tidak melewati server kita.
func (a *App) apiPosterUpload(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	e, ok := a.managedEvent(w, r, u)
	if !ok || !a.posterStore(w, r) {
		return
	}
	var in struct {
		ContentType string `json:"content_type"`
		Size        int64  `json:"size"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	ext, ok := posterTypes[in.ContentType]
	if !ok || in.Size < 1 || in.Size > maxPoster {
		writeValidation(w, r, map[string]string{
			"content_type": "JPEG, PNG, atau WebP",
			"size":         "1 byte sampai 2 MiB"})
		return
	}
	key := fmt.Sprintf("events/%d/poster-%s%s", e.ID,
		strings.ToLower(rand.Text()), ext)
	ttl := 10 * time.Minute
	url, err := a.Posters.PresignPut(r.Context(), key, in.ContentType,
		in.Size, ttl)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"key":        key,
		"method":     http.MethodPut,
		"url":        url,
		"headers":    map[string]string{"Content-Type": in.ContentType},
		"expires_at": time.Now().Add(ttl).UTC().Truncate(time.Second),
	})
}

// apiSetPoster memasang poster yang sudah diunggah. Server memeriksa
// sendiri objeknya: ada, ukurannya wajar, dan isinya memang gambar.
func (a *App) apiSetPoster(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	e, ok := a.managedEvent(w, r, u)
	if !ok || !a.posterStore(w, r) {
		return
	}
	var in struct {
		Key string `json:"key"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	// Kunci harus milik acara ini, bukan objek acara lain.
	prefix := fmt.Sprintf("events/%d/poster-", e.ID)
	invalid := func(msg string) {
		writeValidation(w, r, map[string]string{"key": msg})
	}
	if !strings.HasPrefix(in.Key, prefix) {
		invalid("bukan kunci poster acara ini")
		return
	}
	obj, err := a.Posters.Stat(r.Context(), in.Key)
	switch {
	case errors.Is(err, storage.ErrNotFound):
		invalid("berkas belum diunggah")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	case obj.Size > maxPoster || posterTypes[obj.ContentType] == "":
		invalid("jenis atau ukuran berkas tidak diizinkan")
		return
	}
	// Content-Type di object storage berasal dari klien; pastikan
	// isinya cocok dengan memeriksa byte pertama berkas.
	head, err := a.Posters.Peek(r.Context(), in.Key, 512)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	if http.DetectContentType(head) != obj.ContentType {
		invalid("isi berkas tidak sesuai jenisnya")
		return
	}
	if err := a.Events.SetPoster(r.Context(), e.ID, in.Key); err != nil {
		a.serverError(w, r, err)
		return
	}
	e, err = a.Events.Get(r.Context(), e.ID) // versi baru untuk ETag
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("ETag", etag(e))
	writeJSON(w, http.StatusOK, toJSON(e))
}
