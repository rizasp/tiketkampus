package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"tiketkampus/internal/auth"
)

// Collection adalah bentuk respons semua daftar di API v1. Next
// berisi URL halaman berikutnya dan tidak ada di halaman terakhir.
type Collection[T any] struct {
	Items []T    `json:"items"`
	Next  string `json:"next,omitempty"`
}

// writeJSON sengaja mengabaikan kesalahan Encode: kesalahan di titik
// ini hampir selalu berarti klien sudah memutus koneksi.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false) // "&" di URL bertanda tangan tetap "&"
	enc.Encode(v)
}

// decodeJSON membaca tepat satu objek JSON dari badan request, sama
// seperti helper di Program 7.7. mediaType kosong berarti
// application/json. Bila gagal, respons kesalahan sudah ditulis dan
// hasilnya false.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any,
	mediaType string) bool {
	if mediaType == "" {
		mediaType = "application/json"
	}
	mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mt != mediaType {
		writeProblem(w, r, pMediaType, "Gunakan "+mediaType+".")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16) // 64 KiB
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var tooBig *http.MaxBytesError
	err := dec.Decode(dst)
	if err == nil {
		// Decode kedua harus menemukan akhir badan pesan (io.EOF).
		err2 := dec.Decode(&struct{}{})
		switch {
		case errors.As(err2, &tooBig):
			err = err2
		case err2 != io.EOF:
			err = errors.New("lebih dari satu nilai JSON")
		}
	}
	switch {
	case err == nil:
		return true
	case errors.As(err, &tooBig):
		writeProblem(w, r, pTooLarge, "Batasnya 64 KiB.")
	default:
		// Pesan dari encoding/json (mis. field tidak dikenal) membantu
		// klien memperbaiki request dan tidak membocorkan isi server.
		writeProblem(w, r, pBadRequest,
			strings.TrimPrefix(err.Error(), "json: "))
	}
	return false
}

// pathID membaca {id} dari path. ID yang bukan bilangan positif
// dijawab 404: bagi klien, resource dengan ID itu memang tidak ada.
func pathID(w http.ResponseWriter, r *http.Request, what string) (int,
	bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		writeProblem(w, r, pNotFound, what+" tidak ditemukan")
		return 0, false
	}
	return id, true
}

// queryLimit membaca parameter limit (bawaan 20, maksimum max).
func queryLimit(w http.ResponseWriter, r *http.Request, max int) (int,
	bool) {
	s := r.URL.Query().Get("limit")
	if s == "" {
		return 20, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > max {
		badParameter(w, r, "limit",
			fmt.Sprintf("harus bilangan bulat 1 sampai %d", max))
		return 0, false
	}
	return n, true
}

// nextURL adalah URL request ini dengan parameter cursor diganti,
// sehingga filter dan limit ikut terbawa ke halaman berikutnya.
func nextURL(r *http.Request, cursor string) string {
	u := *r.URL
	q := u.Query()
	q.Set("cursor", cursor)
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

// serverError mencatat detail kesalahan di log, tetapi hanya mengirim
// pesan umum ke klien agar detail internal tidak bocor.
func (a *App) serverError(w http.ResponseWriter, r *http.Request,
	err error) {
	if unstorable(err) {
		writeProblem(w, r, pBadRequest, "Teks memuat karakter terlarang.")
		return
	}
	if errors.Is(err, auth.ErrBusy) {
		// Diacak supaya yang ditolak bersama tidak kembali bersama.
		w.Header().Set("Retry-After", strconv.Itoa(5+rand.IntN(11)))
		writeProblem(w, r, pBusy, "Banyak orang masuk bersamaan. "+
			"Coba lagi sebentar lagi.")
		return
	}
	if errors.Is(err, context.Canceled) {
		return // pengirimnya sudah pergi: tidak ada yang rusak
	}
	a.Log.ErrorContext(r.Context(), "kesalahan server", "err", err)
	writeProblem(w, r, pServer, "")
}

// unstorable: PostgreSQL menolak byte nol dan UTF-8 yang rusak. Itu
// kesalahan pengirim, bukan kesalahan server.
func unstorable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) &&
		(pgErr.Code == "22021" || pgErr.Code == "22P05")
}
