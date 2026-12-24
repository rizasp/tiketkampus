package web

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
)

// problemBase adalah awalan URI jenis masalah. Di produksi setiap URI
// sebaiknya dapat dibuka dan berisi penjelasan untuk manusia; daftar
// lengkapnya ada di openapi.yaml (components.responses).
const problemBase = "https://tiket.kampus.example/problems/"

// ProblemType adalah satu jenis masalah: URI, kode status, dan judul
// yang sama untuk setiap kejadian. Rincian per kejadian ada di detail.
type ProblemType struct {
	Slug   string
	Status int
	Title  string
}

var (
	pBadRequest   = ProblemType{"bad-request", 400, "Request tidak valid"}
	pBadParameter = ProblemType{"invalid-parameter", 400,
		"Parameter tidak valid"}
	pUnauthenticated = ProblemType{"unauthenticated", 401,
		"Belum masuk"}
	pForbidden  = ProblemType{"forbidden", 403, "Akses ditolak"}
	pNotFound   = ProblemType{"not-found", 404, "Tidak ditemukan"}
	pEmailTaken = ProblemType{"email-taken", 409, "Email sudah terdaftar"}
	pOwnsEvents = ProblemType{"owns-events", 409,
		"Akun masih memiliki acara"}
	pOldNotice = ProblemType{"old-notice", 409,
		"Pemberitahuan privasi sudah berganti"}
	pSoldOut     = ProblemType{"sold-out", 409, "Tiket habis"}
	pSalesClosed = ProblemType{"sales-closed", 409,
		"Penjualan sudah ditutup"}
	pPersonLimit = ProblemType{"person-limit", 409,
		"Batas tiket per orang tercapai"}
	pNotCancellable = ProblemType{"not-cancellable", 409,
		"Pesanan tidak dapat dibatalkan"}
	pNotPayable = ProblemType{"not-payable", 409,
		"Pesanan tidak menunggu pembayaran"}
	pNotExtendable = ProblemType{"not-extendable", 409,
		"Batas waktu tidak dapat diperpanjang"}
	pQueueOnly = ProblemType{"queue-only", 409,
		"Tiket ini dijual lewat antrean"}
	pStale = ProblemType{"stale-version", 412,
		"Data sudah diubah pihak lain"}
	pTooLarge  = ProblemType{"too-large", 413, "Badan pesan terlalu besar"}
	pMediaType = ProblemType{"unsupported-media-type", 415,
		"Content-Type tidak didukung"}
	pValidation = ProblemType{"validation", 422, "Masukan tidak valid"}
	pKeyReused  = ProblemType{"idempotency-key-reused", 422,
		"Idempotency-Key dipakai untuk request lain"}
	pNeedIfMatch = ProblemType{"if-match-required", 428,
		"Header If-Match wajib"}
	pRateLimited = ProblemType{"rate-limited", 429,
		"Terlalu banyak request"}
	pQuotaUsed = ProblemType{"assistant-quota", 429,
		"Jatah pertanyaan hari ini habis"}
	pServer = ProblemType{"server-error", 500,
		"Terjadi kesalahan di server"}
	pUnavailable = ProblemType{"unavailable", 503,
		"Layanan belum tersedia"}
	pBusy = ProblemType{"busy", 503, "Server sedang ramai"}
)

// FieldError menunjuk satu masukan yang salah: Pointer (JSON Pointer,
// RFC 6901) untuk field di badan request, Parameter untuk query.
type FieldError struct {
	Pointer   string `json:"pointer,omitempty"`
	Parameter string `json:"parameter,omitempty"`
	Detail    string `json:"detail"`
}

// Problem adalah badan respons application/problem+json (RFC 9457).
// Errors dan RequestID adalah field tambahan (extension members).
type Problem struct {
	Type      string       `json:"type"`
	Title     string       `json:"title"`
	Status    int          `json:"status"`
	Detail    string       `json:"detail,omitempty"`
	Instance  string       `json:"instance,omitempty"`
	Errors    []FieldError `json:"errors,omitempty"`
	RequestID string       `json:"request_id,omitempty"`
}

func newProblem(r *http.Request, pt ProblemType, detail string) Problem {
	return Problem{Type: problemBase + pt.Slug, Title: pt.Title,
		Status: pt.Status, Detail: detail, Instance: r.URL.Path,
		RequestID: RequestIDFrom(r.Context())}
}

// writeProblemJSON menulis p. Kesalahan Encode diabaikan karena
// hampir selalu berarti klien sudah memutus koneksi.
func writeProblemJSON(w http.ResponseWriter, p Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(p.Status)
	json.NewEncoder(w).Encode(p)
}

// writeProblem mengirim satu masalah berjenis pt.
func writeProblem(w http.ResponseWriter, r *http.Request, pt ProblemType,
	detail string) {
	writeProblemJSON(w, newProblem(r, pt, detail))
}

// writeValidation mengirim 422 dengan satu FieldError per field di
// badan request. Kunci errs adalah nama field JSON tingkat atas.
func writeValidation(w http.ResponseWriter, r *http.Request,
	errs map[string]string) {
	p := newProblem(r, pValidation, "Periksa field yang ditandai.")
	for _, f := range slices.Sorted(maps.Keys(errs)) {
		p.Errors = append(p.Errors,
			FieldError{Pointer: "/" + f, Detail: errs[f]})
	}
	writeProblemJSON(w, p)
}

// badParameter mengirim 400 untuk parameter query yang salah.
func badParameter(w http.ResponseWriter, r *http.Request, name,
	detail string) {
	p := newProblem(r, pBadParameter, "")
	p.Errors = []FieldError{{Parameter: name, Detail: detail}}
	writeProblemJSON(w, p)
}
