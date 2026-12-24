package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"tiketkampus/internal/assistant"
	"tiketkampus/internal/auth"
)

var uuidShape = regexp.MustCompile(
	`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// withAssistant menjawab 503 bila TIKET_LLM_URL tidak diisi.
func (a *App) withAssistant(h userHandler) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request,
		u auth.User) {
		if a.Assistant == nil {
			writeProblem(w, r, pUnavailable, "Asisten dimatikan.")
			return
		}
		h(w, r, u)
	})
}

// apiAsk: POST /api/v1/assistant/messages. Jawabannya aliran SSE.
func (a *App) apiAsk(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	var in struct {
		Question       string `json:"question"`
		ConversationID string `json:"conversation_id"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	in.Question = strings.TrimSpace(in.Question)
	errs := map[string]string{}
	if n := utf8.RuneCountInString(in.Question); n < 1 ||
		n > assistant.MaxQuestion {
		errs["question"] = fmt.Sprintf("harus 1 sampai %d karakter",
			assistant.MaxQuestion)
	}
	if in.ConversationID != "" &&
		!uuidShape.MatchString(in.ConversationID) {
		errs["conversation_id"] = "bukan ID percakapan"
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	turn, err := a.Assistant.Begin(r.Context(), u.ID,
		in.ConversationID, in.Question)
	switch {
	case errors.Is(err, assistant.ErrTooMany):
		writeProblem(w, r, pQuotaUsed, "Jatahnya terisi lagi besok.")
		return
	case errors.Is(err, assistant.ErrBusy):
		w.Header().Set("Retry-After", "10")
		writeProblem(w, r, pUnavailable, "Asisten sedang penuh.")
		return
	case err != nil:
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	send := func(name string, data any) {
		// Batas waktu per kiriman, seperti siaran stok (Bab 14). Bila
		// gagal, r.Context() ikut selesai dan model berhenti.
		rc.SetWriteDeadline(time.Now().Add(streamWrite))
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, b)
		rc.Flush()
	}
	send("start", turn)
	turn.Run(withoutDeadline(r).Context(), send)
}

// apiRate: PUT /api/v1/assistant/messages/{id}/rating.
func (a *App) apiRate(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	var in struct {
		Rating int `json:"rating"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	if in.Rating != 1 && in.Rating != -1 {
		writeValidation(w, r, map[string]string{
			"rating": "harus 1 atau -1"})
		return
	}
	a.assistantDone(w, r, func(id string) error {
		return a.Assistant.Rate(r.Context(), u.ID, id, in.Rating)
	})
}

// apiForget: DELETE /api/v1/assistant/conversations/{id}.
func (a *App) apiForget(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	a.assistantDone(w, r, func(id string) error {
		return a.Assistant.Forget(r.Context(), u.ID, id)
	})
}

func (a *App) assistantDone(w http.ResponseWriter, r *http.Request,
	do func(id string) error) {
	err := assistant.ErrNotFound
	if id := r.PathValue("id"); uuidShape.MatchString(id) {
		err = do(id)
	}
	switch {
	case errors.Is(err, assistant.ErrNotFound):
		writeProblem(w, r, pNotFound, "Percakapan tidak ditemukan")
	case err != nil:
		a.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
