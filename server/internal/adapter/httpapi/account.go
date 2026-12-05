package httpapi

import (
	"net/http"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// 秘密の再設定、秘密の変更、本人の連絡先、連絡先の変更の操作(「秘密と連絡先」の仕様)と、プロフィールの保存
// (「プロフィールの編集」の仕様)を受ける。
//
// 認証を要しない操作(再設定の2つ)は、登録と同じく、形式に合わない要求を、ここで invalid_input にする。
// 認証を要する操作は、形式に合わない要求も、拒否せずに、印(Malformed)を付けて、ユースケースを呼ぶ。ログイン状態の
// 確認を、形式の確認より先に行うためである(RL-15。送信と同じ扱い)。本文の大きさの上限は、登録とログインと同じである。

// RequestSecretReset は、「秘密の再設定を申し込む」を受ける。displayLanguage の扱いは、RequestSignup と同じである。
func (h *Handler) RequestSecretReset(w http.ResponseWriter, r *http.Request) {
	raw, ok := decodeJSONObject(w, r, maxAccountBodyBytes)
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	fields, ok := requiredStringFields(raw, "contact")
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	err := h.uc.SecretResetRequester.Request(r.Context(), usecase.RequestSecretResetInput{
		Contact:         fields["contact"],
		DisplayLanguage: lenientStringField(raw, "displayLanguage"),
		Source:          sourceOf(r),
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// CompleteSecretReset は、「秘密の再設定を完了する」を受ける。ログイン状態は、与えない。Cookie は、変えない。
func (h *Handler) CompleteSecretReset(w http.ResponseWriter, r *http.Request) {
	fields, ok := decodeStringFields(w, r, maxAccountBodyBytes, "secretResetCredential", "secret")
	if !ok {
		writeError(w, openapi.InvalidInput)
		return
	}
	err := h.uc.SecretResetCompleter.Complete(r.Context(), usecase.CompleteSecretResetInput{
		Credential: fields["secretResetCredential"],
		Secret:     fields["secret"],
		Source:     sourceOf(r),
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// ChangeSecret は、「秘密を変更する」を受ける。Cookie は、変えない(SC-D6)。
func (h *Handler) ChangeSecret(w http.ResponseWriter, r *http.Request) {
	fields, ok := decodeStringFields(w, r, maxAccountBodyBytes, "currentSecret", "secret")
	err := h.uc.SecretChanger.Change(r.Context(), usecase.ChangeSecretInput{
		Actor:         actorOf(r),
		Source:        sourceOf(r),
		CurrentSecret: fields["currentSecret"],
		Secret:        fields["secret"],
		Malformed:     !ok,
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// GetOwnContact は、「本人の連絡先を取得する」を受ける。連絡先を含む応答は、これだけである(ADR-046)。
func (h *Handler) GetOwnContact(w http.ResponseWriter, r *http.Request) {
	out, err := h.uc.OwnContactReader.Read(r.Context(), usecase.ReadOwnContactInput{Actor: actorOf(r), Source: sourceOf(r)})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, openapi.OwnContact{Contact: out.Contact})
}

// RequestContactChange は、「連絡先の変更を申し込む」を受ける。displayLanguage の扱いは、RequestSignup と同じである。
func (h *Handler) RequestContactChange(w http.ResponseWriter, r *http.Request) {
	in := usecase.RequestContactChangeInput{Actor: actorOf(r), Source: sourceOf(r)}
	raw, ok := decodeJSONObject(w, r, maxAccountBodyBytes)
	var fields map[string]string
	if ok {
		fields, ok = requiredStringFields(raw, "currentSecret", "contact")
	}
	if ok {
		in.CurrentSecret = fields["currentSecret"]
		in.Contact = fields["contact"]
		in.DisplayLanguage = lenientStringField(raw, "displayLanguage")
	}
	in.Malformed = !ok
	if err := h.uc.ContactChangeRequester.Request(r.Context(), in); err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// CompleteContactChange は、「連絡先の変更を完了する」を受ける。
func (h *Handler) CompleteContactChange(w http.ResponseWriter, r *http.Request) {
	fields, ok := decodeStringFields(w, r, maxAccountBodyBytes, "contactChangeCredential")
	err := h.uc.ContactChangeCompleter.Complete(r.Context(), usecase.CompleteContactChangeInput{
		Actor:      actorOf(r),
		Source:     sourceOf(r),
		Credential: fields["contactChangeCredential"],
		Malformed:  !ok,
	})
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeNoContent(w)
}

// UpdateProfile は、「プロフィールを保存する」を受ける(UC-05)。本文の、識別名と表示名は、どちらも省いてよい
// (省いた項目は、変えない。PF-D5)。項目が文字列でない本文は、形式に合わないものとして、印を付けて、
// ユースケースを呼ぶ(ログイン状態の確認を、形式の確認より先に行うため。RL-15)。どちらの項目も持たない本文の
// 拒否は、usecase が行う(DD-19)。対象の利用者を指定する項目は、読まない(PF-06)。
func (h *Handler) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	in := usecase.SaveProfileInput{Actor: actorOf(r), Source: sourceOf(r)}
	raw, ok := decodeJSONObject(w, r, maxAccountBodyBytes)
	if ok {
		var handleOK, nameOK bool
		in.Handle, in.HasHandle, handleOK = optionalStringField(raw, "handle")
		in.DisplayName, in.HasDisplayName, nameOK = optionalStringField(raw, "displayName")
		ok = handleOK && nameOK
	}
	if !ok {
		in = usecase.SaveProfileInput{Actor: in.Actor, Source: in.Source, Malformed: true}
	}
	out, err := h.uc.ProfileEditor.Save(r.Context(), in)
	if err != nil {
		writeUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toProfile(out.Profile))
}
