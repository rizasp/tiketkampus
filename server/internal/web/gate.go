package web

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/gate"
)

// GateService dipenuhi gate.Service; test memakai versi palsu.
type GateService interface {
	Door(ctx context.Context, eventID int) (gate.Door, error)
	Record(ctx context.Context, eventID, userID int, gate string,
		scans []gate.Scan) ([]gate.Outcome, error)
}

// gateEvent memeriksa hak u atas acara di path dan ketersediaan fiturnya.
func (a *App) gateEvent(w http.ResponseWriter, r *http.Request,
	u auth.User) (int, bool) {
	e, ok := a.managedEvent(w, r, u)
	if ok && a.Gate == nil {
		writeProblem(w, r, pUnavailable, "Kunci e-tiket belum dipasang.")
		return 0, false
	}
	return e.ID, ok
}

// apiGate: GET /api/v1/events/{id}/gate, bekal satu ponsel petugas.
func (a *App) apiGate(w http.ResponseWriter, r *http.Request, u auth.User) {
	id, ok := a.gateEvent(w, r, u)
	if !ok {
		return
	}
	door, err := a.Gate.Door(r.Context(), id)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, door)
}

const maxScans = 100 // satu kiriman; sisanya menyusul

var uuid = regexp.MustCompile(
	`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// apiCheckIns: POST /api/v1/events/{id}/check-ins. Kiriman yang jawabannya
// tidak sampai boleh diulang apa adanya: setiap pemindaian punya ID.
func (a *App) apiCheckIns(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	id, ok := a.gateEvent(w, r, u)
	if !ok {
		return
	}
	var in struct {
		Gate     string      `json:"gate"`
		CheckIns []gate.Scan `json:"check_ins"`
	}
	if !decodeJSON(w, r, &in, "") {
		return
	}
	errs := map[string]string{}
	in.Gate = strings.TrimSpace(in.Gate)
	if n := utf8.RuneCountInString(in.Gate); n < 1 || n > 40 {
		errs["gate"] = "1 sampai 40 karakter"
	}
	if n := len(in.CheckIns); n < 1 || n > maxScans {
		errs["check_ins"] = fmt.Sprintf("1 sampai %d pemindaian", maxScans)
	}
	for i, s := range in.CheckIns {
		if !uuid.MatchString(s.ID) || s.At.IsZero() ||
			len(s.Ticket) > 200 {
			errs[fmt.Sprintf("check_ins/%d", i)] = "id, ticket, atau at " +
				"tidak valid"
		}
	}
	if len(errs) > 0 {
		writeValidation(w, r, errs)
		return
	}
	list, err := a.Gate.Record(r.Context(), id, u.ID, in.Gate, in.CheckIns)
	if err != nil {
		a.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, Collection[gate.Outcome]{Items: list})
}
