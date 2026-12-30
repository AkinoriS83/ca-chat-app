package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// 認証に用いる秘密の、再設定と変更の要求。どれも、Cookie を、設定も、消去もしない。

// applyReset は、再設定の申し込みを受ける(AUTH-28)。
func (h *Handler) applyReset(w http.ResponseWriter, r *http.Request) {
	const operation = "再設定の申し込み"
	in, ok := readJSON[applyResetJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.ApplyReset.Execute(r.Context(), inport.ApplyResetInput{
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

// completeReset は、再設定の完了を受ける(AUTH-30)。
func (h *Handler) completeReset(w http.ResponseWriter, r *http.Request) {
	const operation = "再設定の完了"
	in, ok := readJSON[completeResetJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.CompleteReset.Execute(r.Context(), inport.CompleteResetInput{
		Caller:   caller(r),
		Reset:    in.Reset,
		Secret:   in.Secret,
		Language: textOrNil(in.Language),
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}

// changeSecret は、秘密の変更の要求を受ける(AUTH-36)。
func (h *Handler) changeSecret(w http.ResponseWriter, r *http.Request) {
	const operation = "秘密の変更"
	in, ok := readJSON[changeSecretJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.ChangeSecret.Execute(r.Context(), inport.ChangeSecretInput{Caller: caller(r), Current: in.Current, New: in.New})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}
