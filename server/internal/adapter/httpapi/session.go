package httpapi

import (
	"net/http"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// sessionCookie は、ログイン状態を示す資格を持たせる、Cookie の名前。
// 接頭辞(__Host-)により、ブラウザは、Secure、経路が「/」、Domain なし、のものだけを受け取る(ADR-0010)。
const sessionCookie = "__Host-chat-session"

// sessionToken は、要求に伴う、ログイン状態を示す資格を返す。ない場合は、空である。形式は、確かめない。
func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// setSessionCookie は、資格を、端末に持たせる。指定を、緩めない。環境によって、変えない(ADR-0010)。
func setSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})
}

// login は、ログインの要求を受ける(AUTH-19)。
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	const operation = "ログイン"
	in, ok := readJSON[loginJSON](w, r)
	if !ok {
		h.reject(w, inport.ReasonUnreadable)
		return
	}
	out, err := h.cfg.Login.Execute(r.Context(), inport.LoginInput{Caller: caller(r), Contact: in.Contact, Secret: in.Secret})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	setSessionCookie(w, out.Token, out.ExpiresAt)
	h.writeJSON(w, r, operation, toProfileJSON(out.User))
}

// logout は、ログアウトの要求を受ける(AUTH-25)。
//
// Cookie を消すのは、成功した時だけである。AUTH-03 の拒否で消すと、古い画面の要求の応答が、
// ほかの画面での、新しいログインが設定した Cookie を、消しうる。
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	const operation = "ログアウト"
	if err := h.cfg.Logout.Execute(r.Context(), inport.LogoutInput{Caller: caller(r)}); err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	setSessionCookie(w, "", time.Unix(0, 0))
	h.writeJSON(w, r, operation, emptyJSON{})
}

// currentUser は、ログイン状態を確かめる要求を受ける(AUTH-23)。
func (h *Handler) currentUser(w http.ResponseWriter, r *http.Request) {
	const operation = "ログイン状態を確かめる"
	out, err := h.cfg.CurrentUser.Execute(r.Context(), inport.CurrentUserInput{Caller: caller(r)})
	if err != nil {
		h.writePortError(w, r, operation, err)
		return
	}
	h.writeJSON(w, r, operation, toProfileJSON(out))
}
