package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// wantNoCookie は、応答が、Cookie を、設定も、消去もしないことを確かめる。
func wantNoCookie(t *testing.T, header http.Header) {
	t.Helper()
	if got := header.Values("Set-Cookie"); len(got) != 0 {
		t.Errorf("Cookie を変えた: %v", got)
	}
}

// AUTH-28: 再設定の申し込み。項目を、形式を確かめずに、口へ渡す。
func TestApplyReset(t *testing.T) {
	f := newFixture(t)
	rec := f.do(request("POST", "/api/secret-resets", `{"contact":" A@b ","language":"ja"}`))
	wantJSON(t, rec, http.StatusOK, `{}`)
	wantNoCookie(t, rec.Header())
	if f.reset.in.Caller != (inport.Caller{Source: testSource}) {
		t.Errorf("要求に伴うものが違う: %+v", f.reset.in.Caller)
	}
	wantPtr(t, "contact", f.reset.in.Contact, ptr(" A@b "))
	wantPtr(t, "language", f.reset.in.Language, ptr("ja"))
	wantJSON(t, f.do(request("POST", "/api/secret-resets", `{"contact":null}`)), http.StatusOK, `{}`)
	wantPtr(t, "contact", f.reset.in.Contact, nil)
}

// AUTH-30: 再設定の完了。伴うログイン状態の Cookie を、変えない。
func TestCompleteReset(t *testing.T) {
	f := newFixture(t)
	body := `{"reset":"R","secret":"\u0000 秘密","language":"xx"}`
	rec := f.do(as(request("POST", "/api/secret-resets/completion", body), "alice"))
	wantJSON(t, rec, http.StatusOK, `{}`)
	wantNoCookie(t, rec.Header())
	in := f.finish.in
	if in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", in.Caller)
	}
	wantPtr(t, "reset", in.Reset, ptr("R"))
	wantPtr(t, "secret", in.Secret, ptr("\x00 秘密"))
	wantPtr(t, "language", in.Language, ptr("xx"))
	wantJSON(t, f.do(request("POST", "/api/secret-resets/completion", `{"reset":null}`)), http.StatusOK, `{}`)
	wantPtr(t, "reset", f.finish.in.Reset, nil)
	wantPtr(t, "secret", f.finish.in.Secret, nil)
}

// LNG-07: 文字列でない表示言語と、ない表示言語は、値がないものとして渡し、拒否しない。
func TestResetLanguage(t *testing.T) {
	for _, language := range []string{`null`, `1`, `true`, `["ja"]`, `{"ja":"ja"}`} {
		f := newFixture(t)
		wantJSON(t, f.do(request("POST", "/api/secret-resets", `{"language":`+language+`}`)), http.StatusOK, `{}`)
		wantJSON(t, f.do(request("POST", "/api/secret-resets/completion", `{"language":`+language+`}`)), http.StatusOK, `{}`)
		wantPtr(t, "再設定の申し込み", f.reset.in.Language, nil)
		wantPtr(t, "再設定の完了", f.finish.in.Language, nil)
	}
}

// AUTH-36: 秘密の変更。資格は、Cookie から取り出す。長さ 0 の値は、ないものと、見分ける(AUTH-37)。
func TestChangeSecret(t *testing.T) {
	f := newFixture(t)
	rec := f.do(as(request("PUT", "/api/secret", `{"current":"","new":" 新しい "}`), "alice"))
	wantJSON(t, rec, http.StatusOK, `{}`)
	wantNoCookie(t, rec.Header())
	if f.change.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.change.in.Caller)
	}
	wantPtr(t, "current", f.change.in.Current, ptr(""))
	wantPtr(t, "new", f.change.in.New, ptr(" 新しい "))
	f.do(as(request("PUT", "/api/secret", `{"new":null}`), "alice"))
	wantPtr(t, "current", f.change.in.Current, nil)
	wantPtr(t, "new", f.change.in.New, nil)
}

// 秘密の再設定と変更の、拒否の理由と、状態コード、符号の対応。処理の失敗。どちらでも、Cookie を変えず、記録に書かない。
func TestSecretRejections(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{inport.Rejection{Reason: inport.ReasonInvalidInput}, 400, "invalid_input"},
		{inport.Rejection{Reason: inport.ReasonRateLimited}, 429, "rate_limited"},
		{inport.Rejection{Reason: inport.ReasonLoginRequired}, 401, "login_required"},
		{inport.Rejection{Reason: inport.ReasonResetInvalid}, 422, "reset_invalid"},
		{inport.Rejection{Reason: inport.ReasonSecretTooShort}, 422, "secret_too_short"},
		{inport.Rejection{Reason: inport.ReasonSecretTooLong}, 422, "secret_too_long"},
		{inport.Rejection{Reason: inport.ReasonSecretUnchanged}, 422, "secret_unchanged"},
		{inport.Rejection{Reason: inport.ReasonChangeBlocked}, 429, "change_blocked"},
		{inport.Rejection{Reason: inport.ReasonCurrentSecretWrong}, 422, "current_secret_wrong"},
		{errInjected, 500, "internal"},
	} {
		t.Run(c.code, func(t *testing.T) {
			f := newFixture(t)
			err := fmt.Errorf("包んだ: %w", c.err)
			f.reset.err, f.finish.err, f.change.err = err, err, err
			for _, r := range []*http.Request{
				request("POST", "/api/secret-resets", `{}`),
				request("POST", "/api/secret-resets/completion", `{}`),
				as(request("PUT", "/api/secret", `{}`), "alice"),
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
