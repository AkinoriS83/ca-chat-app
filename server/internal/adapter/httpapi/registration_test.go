package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// httptest.NewRequest が付ける、送信元のアドレス。
const testSource = "192.0.2.1"

// AUTH-08: 登録の申し込み。項目を、形式を確かめずに、口へ渡す。送信元は、接続の相手のアドレスであり、ポートを含めない。
func TestApplyRegistration(t *testing.T) {
	f := newFixture(t)
	r := request("POST", "/api/registrations", `{"contact":" A@b "}`)
	// 転送の経路を示すヘッダーは、読まない。
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	r.Header.Set("Forwarded", "for=203.0.113.9")
	wantJSON(t, f.do(r), http.StatusOK, `{}`)
	if f.apply.in.Caller != (inport.Caller{Source: testSource}) {
		t.Errorf("要求に伴うものが違う: %+v", f.apply.in.Caller)
	}
	wantPtr(t, "contact", f.apply.in.Contact, ptr(" A@b "))

	for _, body := range []string{`{}`, `{"contact":null}`, `null`} {
		wantJSON(t, f.do(request("POST", "/api/registrations", body)), http.StatusOK, `{}`)
		wantPtr(t, "contact", f.apply.in.Contact, nil)
	}
}

// LNG-07: 表示言語は、文字列であれば、対応する言語を示すかを確かめずに、口へ渡す。文字列でない値は、値がないものとして渡し、拒否しない。
func TestApplyRegistrationLanguage(t *testing.T) {
	for name, tt := range map[string]struct {
		body string
		want *string
	}{
		"日本語":     {`{"contact":"a","language":"ja"}`, ptr("ja")},
		"英語":      {`{"contact":"a","language":"en"}`, ptr("en")},
		"対応しない値":  {`{"contact":"a","language":" JA-fr "}`, ptr(" JA-fr ")},
		"エスケープの形": {`{"contact":"a","language":"\u006aa"}`, ptr("ja")},
		"空の文字列":   {`{"contact":"a","language":""}`, ptr("")},
		"項目がない":   {`{"contact":"a"}`, nil},
		"null":    {`{"contact":"a","language":null}`, nil},
		"数":       {`{"contact":"a","language":1}`, nil},
		"真偽の値":    {`{"contact":"a","language":true}`, nil},
		"配列":      {`{"contact":"a","language":["ja"]}`, nil},
		"オブジェクト":  {`{"contact":"a","language":{"ja":"ja"}}`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantJSON(t, f.do(request("POST", "/api/registrations", tt.body)), http.StatusOK, `{}`)
			wantPtr(t, "contact", f.apply.in.Contact, ptr("a"))
			wantPtr(t, "language", f.apply.in.Language, tt.want)
		})
	}
}

// LNG-07、CMN-10: 表示言語の項目でも、正しくない文字の並びと、項目の重なりは、読み取れない要求である。
func TestApplyRegistrationUnreadableLanguage(t *testing.T) {
	for name, body := range map[string]string{
		"正しくない UTF-8":   "{\"contact\":\"a\",\"language\":\"\xff\"}",
		"対にならないサロゲート":   `{"contact":"a","language":"\ud800"}`,
		"配列の中の、正しくない並び": `{"contact":"a","language":["\ud800"]}`,
		"項目の重なり":        `{"contact":"a","language":"ja","language":"ja"}`,
		"途中で終わる":        `{"contact":"a","language":"ja`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantError(t, f.do(request("POST", "/api/registrations", body)), http.StatusBadRequest, "unreadable")
			if f.portCalls() != 0 {
				t.Errorf("口を呼んだ")
			}
		})
	}
}

func TestSource(t *testing.T) {
	for remote, want := range map[string]string{"192.0.2.1:1234": "192.0.2.1", "[2001:db8::1]:1234": "2001:db8::1", "名前のない形": "名前のない形"} {
		r := request("GET", "/", "")
		r.RemoteAddr = remote
		if got := source(r); got != want {
			t.Errorf("source(%q) = %q, want %q", remote, got, want)
		}
	}
}

// AUTH-11: 登録の完了。
func TestCompleteRegistration(t *testing.T) {
	f := newFixture(t)
	body := `{"confirmation":"c","handle":"Ab","displayName":" 名前 ","secret":"\u0000 秘密"}`
	wantJSON(t, f.do(request("POST", "/api/users", body)), http.StatusOK, `{}`)
	in := f.complete.in
	if in.Source != testSource {
		t.Errorf("送信元が違う: %q", in.Source)
	}
	wantPtr(t, "confirmation", in.Confirmation, ptr("c"))
	wantPtr(t, "handle", in.Handle, ptr("Ab"))
	wantPtr(t, "displayName", in.DisplayName, ptr(" 名前 "))
	wantPtr(t, "secret", in.Secret, ptr("\x00 秘密"))

	wantJSON(t, f.do(request("POST", "/api/users", `{"handle":null}`)), http.StatusOK, `{}`)
	in = f.complete.in
	for name, value := range map[string]*string{"confirmation": in.Confirmation, "handle": in.Handle, "displayName": in.DisplayName, "secret": in.Secret} {
		wantPtr(t, name, value, nil)
	}
}

// CMN-10: 読み取れない本体。正しくない文字の並びは、どの項目でも、読み取れない要求である。
func TestUnreadableBody(t *testing.T) {
	for _, route := range []string{
		"POST /api/registrations", "POST /api/users", "POST /api/session",
		"POST /api/secret-resets", "POST /api/secret-resets/completion", "PUT /api/secret",
		"PATCH /api/profile", "POST /api/contact-changes", "POST /api/contact-changes/completion",
	} {
		method, target, _ := strings.Cut(route, " ")
		for name, body := range map[string]string{
			"本体がない":           ``,
			"途中で終わる":          `{"contact":"a"`,
			"配列":              `[]`,
			"文字列でない":          `{"contact":1,"secret":1,"new":1,"handle":1,"change":1}`,
			"項目の重なり":          `{"x":"a","x":"b"}`,
			"正しくない UTF-8":     "{\"contact\":\"\xff\",\"secret\":\"\xff\",\"new\":\"\xff\"}",
			"対にならないサロゲート":     `{"contact":"\ud800","secret":"\ud800","new":"\ud800"}`,
			"知らない項目の、正しくない並び": `{"x":"\ud800"}`,
			"大きすぎる":           `{"x":"` + strings.Repeat("a", maxBodyBytes) + `"}`,
		} {
			t.Run(target+" "+name, func(t *testing.T) {
				f := newFixture(t)
				wantError(t, f.do(request(method, target, body)), http.StatusBadRequest, "unreadable")
				if f.portCalls() != 0 {
					t.Errorf("口を呼んだ")
				}
			})
		}
	}
}

// 登録に関わる拒否の理由と、状態コード、符号の対応。
func TestRegistrationRejections(t *testing.T) {
	for _, c := range []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonInvalidInput, 400, "invalid_input"},
		{inport.ReasonRateLimited, 429, "rate_limited"},
		{inport.ReasonConfirmationInvalid, 422, "confirmation_invalid"},
		{inport.ReasonHandleTaken, 409, "handle_taken"},
	} {
		t.Run(c.code, func(t *testing.T) {
			f := newFixture(t)
			err := fmt.Errorf("包んだ: %w", inport.Rejection{Reason: c.reason})
			f.apply.err, f.complete.err = err, err
			wantError(t, f.do(request("POST", "/api/registrations", `{}`)), c.status, c.code)
			wantError(t, f.do(request("POST", "/api/users", `{}`)), c.status, c.code)
			if got := f.log.String(); got != "" {
				t.Errorf("拒否を、記録に書いた: %s", got)
			}
		})
	}
}

// AUTH-16: 正しくない項目だけを、理由とともに示す。
func TestProfileInvalidResponse(t *testing.T) {
	for want, profile := range map[string]inport.ProfileErrors{
		`{"handle":"too_short","displayName":"empty","secret":"too_long"}`: {Handle: inport.FieldTooShort, DisplayName: inport.FieldEmpty, Secret: inport.FieldTooLong},
		`{"displayName":"invalid_char"}`:                                   {DisplayName: inport.FieldInvalidChar},
	} {
		f := newFixture(t)
		f.complete.err = inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: profile}
		wantJSON(t, f.do(request("POST", "/api/users", `{}`)), http.StatusUnprocessableEntity, `{"error":"profile_invalid","fields":`+want+`}`)
	}
}

// CMN-07、CMN-12: 口が返した処理の失敗は、ユースケースが記録しているため、ハンドラーは、記録しない。
// 応答に直せない拒否は、ハンドラーの中で起きた失敗であり、記録する。
func TestRegistrationFailures(t *testing.T) {
	f := newFixture(t)
	f.apply.err, f.complete.err = errInjected, errInjected
	wantError(t, f.do(request("POST", "/api/registrations", `{}`)), http.StatusInternalServerError, "internal")
	wantError(t, f.do(request("POST", "/api/users", `{}`)), http.StatusInternalServerError, "internal")
	if got := f.log.String(); got != "" {
		t.Errorf("ユースケースが記録した失敗を、もう1度、記録に書いた: %s", got)
	}
	f.apply.err = inport.Rejection{Reason: 999}
	wantError(t, f.do(request("POST", "/api/registrations", `{}`)), http.StatusInternalServerError, "internal")
	if got := f.log.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, testSource) {
		t.Errorf("記録が違う: %q", got)
	}
}
