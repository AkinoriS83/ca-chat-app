package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// プロフィールの編集と、連絡先の変更の要求。どれも、Cookie を、設定も、消去もしない。応答に、連絡先を含めない(AUTH-49)。

// editProfile は、プロフィールの編集の要求を受ける(AUTH-43)。
func (h *Handler) editProfile(w http.ResponseWriter, r *http.Request) {
	const operation = "プロフィールの編集"
	in, ok := readJSON[editProfileJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	out, err := h.cfg.EditProfile.Execute(r.Context(), inport.EditProfileInput{Caller: caller(r), Handle: in.Handle, DisplayName: in.DisplayName})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, toProfileJSON(out))
}

// applyContactChange は、連絡先の変更の申し込みを受ける(AUTH-49)。
func (h *Handler) applyContactChange(w http.ResponseWriter, r *http.Request) {
	const operation = "連絡先の変更の申し込み"
	in, ok := readJSON[applyContactChangeJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.ApplyContactChange.Execute(r.Context(), inport.ApplyContactChangeInput{
		Caller:   caller(r),
		Current:  in.Current,
		Contact:  in.Contact,
		Language: textOrNil(in.Language),
	})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}

// confirmContactChange は、連絡先の確認の完了の要求を受ける(AUTH-51)。
func (h *Handler) confirmContactChange(w http.ResponseWriter, r *http.Request) {
	const operation = "連絡先の確認の完了"
	in, ok := readJSON[confirmContactChangeJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	err := h.cfg.ConfirmContactChange.Execute(r.Context(), inport.ConfirmContactChangeInput{Caller: caller(r), Change: in.Change})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, emptyJSON{})
}
