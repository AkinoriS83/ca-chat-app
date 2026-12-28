package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

var aliceProfile = inport.ProfileOutput{ID: "id-alice", Handle: "alice", DisplayName: "<b>アリス"}

const aliceJSON = `{"id":"id-alice","handle":"alice","displayName":"<b>アリス"}`

// AUTH-19、AUTH-23: ログイン。成功した時に、資格を、Cookie で持たせる。Cookie の指定の、全体を確かめる(ADR-0010)。
func TestLogin(t *testing.T) {
	f := newFixture(t)
	f.login.out = inport.LoginOutput{Token: "newtoken", ExpiresAt: time.Date(2027, 1, 27, 21, 30, 45, 999, time.FixedZone("JST", 9*60*60)), User: aliceProfile}
	rec := f.do(as(request("POST", "/api/session", `{"contact":" A@b.c","secret":" 秘密\n"}`), "old"))
	wantJSON(t, rec, http.StatusOK, aliceJSON)
	const want = "__Host-chat-session=newtoken; Path=/; Expires=Wed, 27 Jan 2027 12:30:45 GMT; HttpOnly; Secure; SameSite=Strict"
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != want {
		t.Errorf("Cookie が違う:\n got  %v\n want %s", got, want)
	}
	if f.login.in.Caller != callerOf("old") {
		t.Errorf("要求に伴うものが違う: %+v", f.login.in.Caller)
	}
	wantPtr(t, "contact", f.login.in.Contact, ptr(" A@b.c"))
	wantPtr(t, "secret", f.login.in.Secret, ptr(" 秘密\n"))

	f.do(request("POST", "/api/session", `{"secret":null}`))
	wantPtr(t, "contact", f.login.in.Contact, nil)
	wantPtr(t, "secret", f.login.in.Secret, nil)
}

// AUTH-25: ログアウト。成功した時に、同じ指定で、過ぎた期限を設定して、Cookie を消す。
func TestLogout(t *testing.T) {
	f := newFixture(t)
	rec := f.do(as(request("DELETE", "/api/session", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{}`)
	const want = "__Host-chat-session=; Path=/; Expires=Thu, 01 Jan 1970 00:00:00 GMT; HttpOnly; Secure; SameSite=Strict"
	if got := rec.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != want {
		t.Errorf("Cookie が違う:\n got  %v\n want %s", got, want)
	}
	if f.logout.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.logout.in.Caller)
	}
}

// AUTH-23: ログイン状態を確かめる。
func TestCurrentUser(t *testing.T) {
	f := newFixture(t)
	f.current.out = aliceProfile
	rec := f.do(as(request("GET", "/api/session", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, aliceJSON)
	if f.current.in.Caller != callerOf("alice") || len(rec.Header().Values("Set-Cookie")) != 0 {
		t.Errorf("要求に伴うものが違うか、Cookie を設定した: %+v", f.current.in.Caller)
	}
}

// 拒否と、失敗では、Cookie を、設定も、消去も、しない。
func TestSessionErrors(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{inport.Rejection{Reason: inport.ReasonLoginRequired}, 401, "login_required"},
		{inport.Rejection{Reason: inport.ReasonInvalidInput}, 400, "invalid_input"},
		{inport.Rejection{Reason: inport.ReasonLoginBlocked}, 429, "login_blocked"},
		{inport.Rejection{Reason: inport.ReasonLoginFailed}, 401, "login_failed"},
		{errInjected, 500, "internal"},
	} {
		t.Run(c.code, func(t *testing.T) {
			f := newFixture(t)
			f.login.err, f.logout.err, f.current.err = c.err, c.err, c.err
			for _, r := range []*http.Request{
				request("POST", "/api/session", `{}`), as(request("DELETE", "/api/session", ""), "alice"), as(request("GET", "/api/session", ""), "alice"),
			} {
				rec := f.do(r)
				wantError(t, rec, c.status, c.code)
				if got := rec.Header().Values("Set-Cookie"); len(got) != 0 {
					t.Errorf("Cookie を変えた: %v", got)
				}
			}
			if got := f.log.String(); got != "" {
				t.Errorf("記録に書いた: %s", got)
			}
		})
	}
}

// AUTH-03: 資格を、形式を確かめずに渡す。Cookie がない場合は、空である。アドレスと、ヘッダーからは、取り出さない。
func TestSessionTokenIsPassedAsIs(t *testing.T) {
	for cookie, want := range map[string]string{
		"":                                "",
		"other=x":                         "",
		"chat-session=x":                  "",
		"__Host-chat-session=":            "",
		"__Host-chat-session=NOT-a-token": "NOT-a-token",
		"a=b; __Host-chat-session=t; c=d": "t",
		"__Host-chat-session=\xff":        "",
	} {
		f := newFixture(t)
		r := request("GET", "/api/session?user=alice&token=alice", "")
		r.Header.Set("X-Chat-User", "alice")
		r.Header.Set("Authorization", "Bearer alice")
		if cookie != "" {
			r.Header.Set("Cookie", cookie)
		}
		f.do(r)
		if f.current.calls != 1 || f.current.in.Token != want {
			t.Errorf("%q: 渡した資格が違う: %q", cookie, f.current.in.Token)
		}
	}
}
