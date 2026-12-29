package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// applyRegistration は、登録の申し込みを受ける(AUTH-08)。
func (h *Handler) applyRegistration(w http.ResponseWriter, r *http.Request) {
	const operation = "登録の申し込み"
	in, ok := readJSON[applyRegistrationJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.ApplyRegistration.Execute(r.Context(), inport.ApplyRegistrationInput{
		Caller:   caller(r),
		Contact:  in.Contact,
		Language: textOrNil(in.Language),
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}

// completeRegistration は、登録の完了を受ける(AUTH-11)。
func (h *Handler) completeRegistration(w http.ResponseWriter, r *http.Request) {
	const operation = "登録の完了"
	in, ok := readJSON[completeRegistrationJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.CompleteRegistration.Execute(r.Context(), inport.CompleteRegistrationInput{
		Caller:       caller(r),
		Confirmation: in.Confirmation,
		Handle:       in.Handle,
		DisplayName:  in.DisplayName,
		Secret:       in.Secret,
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}
