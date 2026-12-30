package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// AUTH-43: プロフィールの編集。項目を、形式を確かめずに、口へ渡し、変更後のプロフィールを返す。ない項目と、長さ 0 の値を、見分ける。
func TestEditProfile(t *testing.T) {
	f := newFixture(t)
	f.edit.out = inport.ProfileOutput{ID: "id-alice", Handle: "alice_2", DisplayName: "<b>名前"}
	rec := f.do(as(request("PATCH", "/api/profile", `{"handle":"Ab","displayName":""}`), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"id":"id-alice","handle":"alice_2","displayName":"<b>名前"}`)
	wantNoCookie(t, rec.Header())
	if f.edit.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.edit.in.Caller)
	}
	wantPtr(t, "handle", f.edit.in.Handle, ptr("Ab"))
	wantPtr(t, "displayName", f.edit.in.DisplayName, ptr(""))
	f.do(as(request("PATCH", "/api/profile", `{"handle":null}`), "alice"))
	wantPtr(t, "handle", f.edit.in.Handle, nil)
	wantPtr(t, "displayName", f.edit.in.DisplayName, nil)
}

// AUTH-47: 正しくない項目だけを、理由とともに示す。
func TestEditProfileInvalidResponse(t *testing.T) {
	f := newFixture(t)
	f.edit.err = inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: inport.ProfileErrors{DisplayName: inport.FieldTooLong}}
	wantJSON(t, f.do(as(request("PATCH", "/api/profile", `{}`), "alice")), http.StatusUnprocessableEntity, `{"error":"profile_invalid","fields":{"displayName":"too_long"}}`)
}

// AUTH-49、LNG-07: 連絡先の変更の申し込み。文字列でない表示言語は、値がないものとして渡し、拒否しない。
func TestApplyContactChange(t *testing.T) {
	f := newFixture(t)
	rec := f.do(as(request("POST", "/api/contact-changes", `{"current":"","contact":" A@b ","language":"ja"}`), "alice"))
	wantJSON(t, rec, http.StatusOK, `{}`)
	wantNoCookie(t, rec.Header())
	if f.contact.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.contact.in.Caller)
	}
	wantPtr(t, "current", f.contact.in.Current, ptr(""))
	wantPtr(t, "contact", f.contact.in.Contact, ptr(" A@b "))
	wantPtr(t, "language", f.contact.in.Language, ptr("ja"))
	for _, language := range []string{`null`, `1`, `true`, `["ja"]`, `{"ja":"ja"}`} {
		wantJSON(t, f.do(as(request("POST", "/api/contact-changes", `{"language":`+language+`}`), "alice")), http.StatusOK, `{}`)
		wantPtr(t, "language", f.contact.in.Language, nil)
		wantPtr(t, "current", f.contact.in.Current, nil)
		wantPtr(t, "contact", f.contact.in.Contact, nil)
	}
}

// AUTH-51: 連絡先の確認の完了。
func TestConfirmContactChange(t *testing.T) {
	f := newFixture(t)
	rec := f.do(as(request("POST", "/api/contact-changes/completion", `{"change":"C"}`), "alice"))
	wantJSON(t, rec, http.StatusOK, `{}`)
	wantNoCookie(t, rec.Header())
	if f.confirm.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.confirm.in.Caller)
	}
	wantPtr(t, "change", f.confirm.in.Change, ptr("C"))
	f.do(as(request("POST", "/api/contact-changes/completion", `{}`), "alice"))
	wantPtr(t, "change", f.confirm.in.Change, nil)
}

// プロフィールの編集と、連絡先の変更の、拒否の理由と、状態コード、符号の対応。処理の失敗。どちらでも、Cookie を変えず、記録に書かない。
func TestProfileRejections(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{inport.Rejection{Reason: inport.ReasonLoginRequired}, 401, "login_required"},
		{inport.Rejection{Reason: inport.ReasonRateLimited}, 429, "rate_limited"},
		{inport.Rejection{Reason: inport.ReasonInvalidInput}, 400, "invalid_input"},
		{inport.Rejection{Reason: inport.ReasonHandleTaken}, 409, "handle_taken"},
		{inport.Rejection{Reason: inport.ReasonContactInvalid}, 422, "contact_invalid"},
		{inport.Rejection{Reason: inport.ReasonChangeBlocked}, 429, "change_blocked"},
		{inport.Rejection{Reason: inport.ReasonCurrentSecretWrong}, 422, "current_secret_wrong"},
		{inport.Rejection{Reason: inport.ReasonContactChangeInvalid}, 422, "contact_change_invalid"},
		{errInjected, 500, "internal"},
	} {
		t.Run(c.code, func(t *testing.T) {
			f := newFixture(t)
			err := fmt.Errorf("包んだ: %w", c.err)
			f.edit.err, f.contact.err, f.confirm.err = err, err, err
			for _, r := range []*http.Request{
				as(request("PATCH", "/api/profile", `{}`), "alice"),
				as(request("POST", "/api/contact-changes", `{}`), "alice"),
				as(request("POST", "/api/contact-changes/completion", `{}`), "alice"),
			} {
				rec := f.do(r)
				wantError(t, rec, c.status, c.code)
				wantNoCookie(t, rec.Header())
			}
			if got := f.log.String(); got != "" {
				t.Errorf("記録に書いた: %s", got)
			}
		})
	}
}
