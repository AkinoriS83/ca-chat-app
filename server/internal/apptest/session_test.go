package apptest

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// sessionCookie は、ログイン状態を示す資格を持たせる、Cookie の名前。
const sessionCookie = "__Host-chat-session"

// profile は、利用者のプロフィールの、応答の形を返す。
func (u user) profile(t *testing.T) string {
	t.Helper()
	data, err := json.Marshal(struct {
		ID          string `json:"id"`
		Handle      string `json:"handle"`
		DisplayName string `json:"displayName"`
	}{u.id, u.handle, u.name})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// loginWith は、連絡先と秘密で、ログインを求める。from の資格を伴う。
func (e *env) loginWith(from user, contact, secret string) response {
	e.t.Helper()
	return e.do("POST", "/api/session", from, jsonBody(e.t, map[string]string{"contact": contact, "secret": secret}))
}

// login は、資格を伴わずに(別の端末として)ログインし、与えられた資格を持つ利用者を返す。
func (e *env) login(u user) user {
	e.t.Helper()
	return e.loginFrom(nobody, u)
}

// loginFrom は、from の資格を伴って(同じ端末で)ログインし、与えられた資格を持つ利用者を返す。
func (e *env) loginFrom(from, u user) user {
	e.t.Helper()
	body := jsonBody(e.t, map[string]string{"contact": u.contact, "secret": testSecret})
	resp, header := e.send("POST", "/api/session", from, body, http.Header{"X-Chat-Client": {"1"}})
	if resp.status != http.StatusOK {
		e.t.Fatalf("ログインできない: %d %s", resp.status, resp.body)
	}
	var out struct{ ID, Handle, DisplayName string }
	if err := json.Unmarshal([]byte(resp.body), &out, json.MatchCaseInsensitiveNames(true)); err != nil {
		e.t.Fatal(err)
	}
	if out.Handle != u.handle || out.DisplayName != u.name {
		e.t.Fatalf("プロフィールが違う: %+v", out)
	}
	cookies := header.Values("Set-Cookie")
	if len(cookies) != 1 {
		e.t.Fatalf("Cookie の数が違う: %d", len(cookies))
	}
	value, attributes, _ := strings.Cut(strings.TrimPrefix(cookies[0], sessionCookie+"="), ";")
	for _, attribute := range []string{"Path=/", "HttpOnly", "Secure", "SameSite=Strict", "Expires="} {
		if !strings.Contains(attributes, attribute) {
			e.t.Errorf("Cookie の指定に、%s がない: %s", attribute, attributes)
		}
	}
	u.id = out.ID
	return u.with(value)
}

// join は、要求で、利用者を登録し、ログインする。
func (e *env) join(name string) user {
	e.t.Helper()
	u := user{handle: name + "_" + randomHex(e.t, 6), name: "<b>" + name + "</b> " + randomHex(e.t, 4), contact: newContact(e.t)}
	wantOK(e.t, e.complete(e.mustApply(u.contact), u.handle, u.name, testSecret), `{}`)
	return e.login(u)
}

// saveSession は、期限を指定したログイン状態を、保管先に、直接作り、その資格を返す。
func (e *env) saveSession(u user, expiresAt time.Time) string {
	e.t.Helper()
	token, err := domain.NewToken(strings.NewReader(randomHex(e.t, 32)))
	if err != nil {
		e.t.Fatal(err)
	}
	secret, _, err := e.store.FindSecretByID(e.t.Context(), domain.UserID(u.id))
	if err != nil {
		e.t.Fatal(err)
	}
	if _, created, err := e.store.ReplaceSession(e.t.Context(), nil, token.Hash(), domain.UserID(u.id), secret, expiresAt); err != nil || !created {
		e.t.Fatalf("ログイン状態を作れない: %v %v", created, err)
	}
	return token.Reveal()
}

// AUTH-19、AUTH-23、AUTH-26: 同じ端末での新しいログインは、伴っていたログイン状態を無効にし、その配信の接続を、すべて閉じる。
// 別の端末のログイン状態は、変わらない。
func TestLoginReplacesSession(t *testing.T) {
	e := newChatEnv(t)
	screen1, screen2 := e.stream(e.alice), e.stream(e.alice)
	otherDevice := e.login(e.alice)
	otherStream := e.stream(otherDevice)
	if otherDevice.token == e.alice.token {
		t.Fatalf("ログインのたびに、資格が変わらない")
	}

	// 照合に失敗した要求は、伴うログイン状態を、変えない。
	wantError(t, e.loginWith(e.alice, e.bob.contact, "違う"), http.StatusUnauthorized, "login_failed")
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))

	// 別の利用者として、同じ端末で、ログインする。
	asBob := e.loginFrom(e.alice, e.bob)
	for _, conn := range []*websocket.Conn{screen1, screen2} {
		wantSessionEnded(t, conn)
	}
	wantError(t, e.do("GET", "/api/session", e.alice, ""), http.StatusUnauthorized, "login_required")
	wantOK(t, e.do("GET", "/api/session", asBob, ""), e.bob.profile(t))
	for _, u := range []user{otherDevice, e.bob} {
		wantOK(t, e.do("GET", "/api/session", u, ""), u.profile(t))
	}
	sent := e.mustSendTo(asBob, e.alice.handle, "別の端末へ")
	if got := receive(t, otherStream); got != sent {
		t.Errorf("別の端末に、届かない: %+v", got)
	}
}

// AUTH-25、AUTH-26、MSG-13: ログアウトの後、その資格では、操作できず、配信の接続が閉じ、以後、届かない。
// 同じ利用者の、別の端末には、届き続ける。
func TestLogout(t *testing.T) {
	e := newChatEnv(t)
	other := e.login(e.alice)
	stream, otherStream := e.stream(e.alice), e.stream(other)

	resp, header := e.send("DELETE", "/api/session", e.alice, "", http.Header{"X-Chat-Client": {"1"}})
	wantOK(t, resp, `{}`)
	if got := header.Get("Set-Cookie"); !strings.HasPrefix(got, sessionCookie+"=;") || !strings.Contains(got, "Expires=Thu, 01 Jan 1970") {
		t.Errorf("Cookie を、消していない: %s", got)
	}
	sent := e.mustSendTo(e.bob, e.alice.handle, "ログアウトの後")
	wantSessionEnded(t, stream)
	if got := receive(t, otherStream); got != sent {
		t.Errorf("別の端末に、届かない: %+v", got)
	}
	wantError(t, e.do("DELETE", "/api/session", e.alice, ""), http.StatusUnauthorized, "login_required")
	wantOK(t, e.do("GET", "/api/session", other, ""), e.alice.profile(t))
}

// AUTH-24、AUTH-26: 期限の時点に、操作もメッセージもなくても、配信の接続が閉じ、以後の要求が、拒否される。
func TestSessionExpiry(t *testing.T) {
	e := newChatEnv(t)
	expiresAt := time.Now().Add(time.Second)
	short := e.alice.with(e.saveSession(e.alice, expiresAt))
	conn := e.stream(short)
	wantOK(t, e.do("GET", "/api/session", short, ""), e.alice.profile(t))
	wantSessionEnded(t, conn)
	if time.Now().Before(expiresAt.Truncate(time.Microsecond)) {
		t.Errorf("期限より前に、閉じた")
	}
	wantError(t, e.do("GET", "/api/session", short, ""), http.StatusUnauthorized, "login_required")
}

// AUTH-20、AUTH-22、AC-9: 利用者が居ない場合と、秘密が違う場合の応答が、状態コードと本体まで、同じである。
func TestLoginRejections(t *testing.T) {
	e := newChatEnv(t)
	applied := newContact(t)
	e.mustApply(applied)
	for name, resp := range map[string]response{
		"秘密が違う":        e.loginWith(nobody, e.alice.contact, testSecret+" "),
		"利用者が居ない":      e.loginWith(nobody, newContact(t), testSecret),
		"登録を完了していない":   e.loginWith(nobody, applied, testSecret),
		"連絡先の形式が正しくない": e.loginWith(nobody, "x", testSecret),
		"識別名":          e.loginWith(nobody, e.alice.handle, testSecret),
		"長さが 0 の値":     e.loginWith(nobody, "", ""),
	} {
		t.Run(name, func(t *testing.T) { wantError(t, resp, http.StatusUnauthorized, "login_failed") })
	}
	for _, body := range []string{`{}`, `{"contact":"a@b.c"}`, `{"secret":"x"}`, `{"contact":null,"secret":null}`} {
		wantError(t, e.do("POST", "/api/session", nobody, body), http.StatusBadRequest, "invalid_input")
	}
}

// AUTH-21: 5回の失敗の後は、正しい秘密も、拒否する。連絡先に当たる利用者が居るかどうかに、依らない。
// 既に与えたログイン状態は、変わらない。
func TestLoginBlocked(t *testing.T) {
	e := newChatEnv(t)
	for name, contact := range map[string]string{"利用者が居る": e.alice.contact, "利用者が居ない": newContact(t)} {
		t.Run(name, func(t *testing.T) {
			for range 5 {
				wantError(t, e.loginWith(nobody, contact, "違う"), http.StatusUnauthorized, "login_failed")
			}
			wantError(t, e.loginWith(nobody, strings.ToUpper(contact), testSecret), http.StatusTooManyRequests, "login_blocked")
		})
	}
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))
	e.login(e.bob)
}
