package web

import (
	"context"
	"errors"
	"net/http"

	"tiketkampus/internal/auth"
	"tiketkampus/internal/push"
)

// PushService adalah bagian push.Service yang dipakai lapisan HTTP.
type PushService interface {
	PublicKey() string
	Subscribe(ctx context.Context, userID int, s push.Subscription) error
	Unsubscribe(ctx context.Context, userID int, endpoint string) error
}

// withPush menjawab 503 bila kunci VAPID belum dikonfigurasi.
func (a *App) withPush(h userHandler) http.HandlerFunc {
	return a.requireUser(func(w http.ResponseWriter, r *http.Request,
		u auth.User) {
		if a.Push == nil {
			writeProblem(w, r, pUnavailable, "Pengingat dimatikan.")
			return
		}
		h(w, r, u)
	})
}

func (a *App) apiPushKey(w http.ResponseWriter, r *http.Request,
	_ auth.User) {
	writeJSON(w, http.StatusOK,
		map[string]string{"public_key": a.Push.PublicKey()})
}

func (a *App) apiPushSubscribe(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	var in push.Subscription
	if !decodeJSON(w, r, &in, "") {
		return
	}
	err := a.Push.Subscribe(r.Context(), u.ID, in)
	switch {
	case errors.Is(err, push.ErrInvalid):
		writeValidation(w, r, map[string]string{
			"endpoint": "bukan langganan dari browser yang didukung"})
	case err != nil:
		a.serverError(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (a *App) apiPushUnsubscribe(w http.ResponseWriter, r *http.Request,
	u auth.User) {
	endpoint := r.URL.Query().Get("endpoint")
	if endpoint == "" {
		badParameter(w, r, "endpoint", "wajib diisi")
		return
	}
	if err := a.Push.Unsubscribe(r.Context(), u.ID, endpoint); err != nil {
		a.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
