package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"time"

	"tiketkampus/internal/payment"
	"tiketkampus/internal/service"
)

// webhook adalah pintu untuk gerbang pembayaran. Alamat dan jawabannya
// sama dengan ketika ia masih di aplikasi utama (openapi.yaml), jadi
// gerbang tidak perlu tahu bahwa ia sudah pindah.
func webhook(gate payment.Config, s *store,
	log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter,
		_ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/v1/payments/webhook", func(
		w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<16))
		if err != nil || gate.Verify(r.Header, body, time.Now()) != nil {
			log.WarnContext(r.Context(), "payment_signature_fail")
			problem(w, "forbidden", http.StatusForbidden, "Akses ditolak")
			return
		}
		var in struct {
			Type string `json:"type"`
			Data struct {
				OrderID int `json:"order_id"`
				Amount  int `json:"amount"`
			} `json:"data"`
		}
		if json.Unmarshal(body, &in) != nil {
			problem(w, "bad-request", http.StatusBadRequest,
				"Request tidak valid")
			return
		}
		if in.Type == "payment.succeeded" { // jenis lain diabaikan
			err := s.Receive(r.Context(), received{
				r.Header.Get("webhook-id"), in.Data.OrderID, in.Data.Amount})
			if err != nil {
				log.ErrorContext(r.Context(), "kabar tidak tersimpan",
					"err", err)
				problem(w, "server-error", http.StatusInternalServerError,
					"Terjadi kesalahan di server")
				return
			}
		}
		w.WriteHeader(http.StatusNoContent) // "sudah kami simpan"
	})
	return service.Public(mux)
}

func problem(w http.ResponseWriter, slug string, status int,
	title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"title": title,
		"type":   "https://tiket.kampus.example/problems/" + slug,
		"status": status})
}

type charge struct {
	OrderID int    `json:"order_id"`
	Amount  int    `json:"amount"`
	Back    string `json:"back"` // ke mana pembayar kembali
}

type page struct {
	URL string `json:"url"`
}

// charges adalah pintu untuk aplikasi utama.
func charges(gate payment.Config, token string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/charges", func(w http.ResponseWriter,
		r *http.Request) {
		var in charge
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body,
			1<<12)).Decode(&in)
		if err != nil || in.OrderID < 1 || in.Amount < 1 {
			http.Error(w, "order_id dan amount wajib", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(page{
			gate.PageURL(in.OrderID, in.Amount, in.Back)})
	})
	return service.Partners(token, mux)
}
