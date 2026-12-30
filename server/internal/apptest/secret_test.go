package apptest

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const newSecret = "新しい秘密 battery staple"

// applyReset は、再設定を申し込み、案内の送信の終わりを待つ。
func (e *env) applyReset(contact string) response {
	e.t.Helper()
	resp := e.do("POST", "/api/secret-resets", nobody, jsonBody(e.t, map[string]string{"contact": contact, "language": "ja"}))
	e.waitDetached()
	return resp
}

// mustApplyReset は、申し込みが、受け付けられることを確かめて、案内の行き先から、再設定のための資格を読む。
func (e *env) mustApplyReset(contact string) string {
	e.t.Helper()
	wantOK(e.t, e.applyReset(contact), `{}`)
	reset, found := strings.CutPrefix(e.notifier.last(e.t, contact).link, "http://localhost:8080/#reset=")
	if !found || reset == "" {
		e.t.Fatalf("行き先の形が違う")
	}
	return reset
}

// completeReset は、再設定を完了し、案内の送信の終わりを待つ。
func (e *env) completeReset(reset, secret string) response {
	e.t.Helper()
	resp := e.do("POST", "/api/secret-resets/completion", nobody, jsonBody(e.t, map[string]string{"reset": reset, "secret": secret, "language": "ja"}))
	e.waitDetached()
	return resp
}

func (e *env) changeSecret(actor user, current, next string) response {
	e.t.Helper()
	return e.do("PUT", "/api/secret", actor, jsonBody(e.t, map[string]string{"current": current, "new": next}))
}

// AUTH-28、AUTH-09、AC-9: 利用者が居る場合と、居ない場合の応答は、状態コードと本体まで、同じである。案内は、居る場合にだけ送る。
// 申し込みだけでは、何も変わらない。
func TestApplyReset(t *testing.T) {
	e := newChatEnv(t)
	applied, absent := newContact(t), newContact(t)
	e.mustApply(applied)
	for name, contact := range map[string]string{"居る": e.alice.contact, "居ない": absent, "登録を完了していない": applied} {
		if resp := e.applyReset(strings.ToUpper(contact)); resp != (response{status: http.StatusOK, body: `{}`}) {
			t.Errorf("%s場合の応答が違う: %+v", name, resp)
		}
	}
	if e.notifier.count(absent) != 0 || e.notifier.count(applied) != 1 {
		t.Errorf("居ない利用者へ、案内を送った")
	}
	sent := e.notifier.last(t, e.alice.contact)
	if left := time.Until(sent.expiresAt); left > time.Hour || left < time.Hour-time.Minute || sent.lang != domain.Japanese() {
		t.Errorf("案内が違う: 残り %v、%+v", left, sent.lang)
	}
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))
	e.login(e.alice)
	for _, body := range []string{`{}`, `{"contact":null}`, `{"contact":"x"}`} {
		wantError(t, e.do("POST", "/api/secret-resets", nobody, body), http.StatusBadRequest, "invalid_input")
	}
}

// AUTH-30、AUTH-26、AUTH-09: 完了すると、その利用者の、すべてのログイン状態が無効になり、配信の接続が、符号 4001 で閉じる。
// 新しい秘密でだけ、ログインできる。ログイン状態は、与えられない。ほかの利用者は、変わらない。
func TestReset(t *testing.T) {
	e := newChatEnv(t)
	other := e.login(e.alice)
	first := e.mustApplyReset(e.alice.contact)
	reset := e.mustApplyReset(e.alice.contact)
	streams := []*websocket.Conn{e.stream(e.alice), e.stream(other)}
	bobStream := e.stream(e.bob)

	// 再びの申し込みで、先の資格は、使えなくなる。拒否の後も、後の資格は、使える(AUTH-34、AUTH-35、AUTH-41)。
	wantError(t, e.completeReset(first, newSecret), http.StatusUnprocessableEntity, "reset_invalid")
	wantError(t, e.completeReset(reset, strings.Repeat("a", 14)), http.StatusUnprocessableEntity, "secret_too_short")
	wantError(t, e.completeReset(reset, strings.Repeat("a", 129)), http.StatusUnprocessableEntity, "secret_too_long")
	wantError(t, e.completeReset(reset, testSecret), http.StatusUnprocessableEntity, "secret_unchanged")
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))

	body := jsonBody(t, map[string]string{"reset": reset, "secret": newSecret})
	resp, header := e.send("POST", "/api/secret-resets/completion", e.alice, body, http.Header{"X-Chat-Client": {"1"}})
	wantOK(t, resp, `{}`)
	if len(header.Values("Set-Cookie")) != 0 {
		t.Errorf("再設定の完了の応答で、Cookie を変えた")
	}
	e.waitDetached()
	// 2つの、再設定の案内と、完了の案内。登録の時の、確認の案内を加えて、4つである。
	if sent := e.notifier.last(t, e.alice.contact); sent.link != "" || sent.lang != domain.English() || e.notifier.count(e.alice.contact) != 4 {
		t.Errorf("完了の案内が違う: %+v", sent.lang)
	}
	for _, conn := range streams {
		wantSessionEnded(t, conn)
	}
	for _, device := range []user{e.alice, other} {
		wantError(t, e.do("GET", "/api/session", device, ""), http.StatusUnauthorized, "login_required")
	}
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret), http.StatusUnauthorized, "login_failed")
	if resp := e.loginWith(nobody, e.alice.contact, newSecret); resp.status != http.StatusOK {
		t.Errorf("新しい秘密で、ログインできない: %+v", resp)
	}
	wantError(t, e.completeReset(reset, testSecret), http.StatusUnprocessableEntity, "reset_invalid")

	sent := e.mustSendTo(e.carol, e.bob.handle, "ほかの利用者へ")
	if got := receive(t, bobStream); got != sent {
		t.Errorf("ほかの利用者の接続が、変わった: %+v", got)
	}
}

// AUTH-34: 資格が無効である、どの場合も、応答が同じである。
func TestResetInvalidResponsesAreIdentical(t *testing.T) {
	e := newChatEnv(t)
	used := e.mustApplyReset(e.bob.contact)
	wantOK(t, e.completeReset(used, newSecret), `{}`)
	token, err := domain.NewToken(strings.NewReader(randomHex(t, 32)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.SaveResetApplication(t.Context(), domain.UserID(e.carol.id), domain.RestoreContact(e.carol.contact), token.Hash(), time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	valid := e.mustApplyReset(e.alice.contact)
	for name, body := range map[string]string{
		"ない":          `{}`,
		"形式が正しくない":    jsonBody(t, map[string]string{"reset": "x", "secret": newSecret}),
		"大文字":         jsonBody(t, map[string]string{"reset": strings.ToUpper(valid), "secret": newSecret}),
		"当たらない":       jsonBody(t, map[string]string{"reset": randomHex(t, 32), "secret": newSecret}),
		"使用済み":        jsonBody(t, map[string]string{"reset": used, "secret": testSecret}),
		"期限を過ぎた":      jsonBody(t, map[string]string{"reset": token.Reveal(), "secret": newSecret}),
		"確認のための資格":    jsonBody(t, map[string]string{"reset": e.mustApply(newContact(t)), "secret": newSecret}),
		"ログイン状態の資格":   jsonBody(t, map[string]string{"reset": e.alice.token, "secret": newSecret}),
		"新しい秘密も正しくない": jsonBody(t, map[string]string{"reset": used, "secret": "x"}),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/secret-resets/completion", nobody, body), http.StatusUnprocessableEntity, "reset_invalid")
		})
	}
	// 再設定のための資格を、確認のための資格としても、ログイン状態の資格としても、使えない。
	wantError(t, e.complete(valid, newHandle(t), "名前", testSecret), http.StatusUnprocessableEntity, "confirmation_invalid")
	wantError(t, e.do("GET", "/api/session", nobody.with(valid), ""), http.StatusUnauthorized, "login_required")
}

// AUTH-21、AUTH-28、AUTH-30: 再設定の申し込みだけでは、ログインの制限は終わらない。完了すると、すぐに、ログインできる。
func TestResetEndsLoginBlock(t *testing.T) {
	e := newChatEnv(t)
	for range 5 {
		wantError(t, e.loginWith(nobody, e.alice.contact, "違う"), http.StatusUnauthorized, "login_failed")
	}
	reset := e.mustApplyReset(e.alice.contact)
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret), http.StatusTooManyRequests, "login_blocked")
	wantOK(t, e.completeReset(reset, newSecret), `{}`)
	if resp := e.loginWith(nobody, e.alice.contact, newSecret); resp.status != http.StatusOK {
		t.Errorf("再設定の後に、ログインできない: %+v", resp)
	}
}

// AUTH-36、AUTH-26: 操作した端末のログイン状態は、変わらず、配信の接続も、閉じない。ほかの端末のものは、無効になる。
func TestChangeSecret(t *testing.T) {
	e := newChatEnv(t)
	other := e.login(e.alice)
	own, otherStream := e.stream(e.alice), e.stream(other)

	body := jsonBody(t, map[string]string{"current": testSecret, "new": newSecret})
	resp, header := e.send("PUT", "/api/secret", e.alice, body, http.Header{"X-Chat-Client": {"1"}})
	wantOK(t, resp, `{}`)
	if len(header.Values("Set-Cookie")) != 0 {
		t.Errorf("秘密の変更の応答で、Cookie を変えた")
	}
	wantSessionEnded(t, otherStream)
	wantError(t, e.do("GET", "/api/session", other, ""), http.StatusUnauthorized, "login_required")
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))
	sent := e.mustSendTo(e.bob, e.alice.handle, "変更の後")
	if got := receive(t, own); got != sent {
		t.Errorf("操作した端末に、届かない: %+v", got)
	}
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret), http.StatusUnauthorized, "login_failed")
	if resp := e.loginWith(nobody, e.alice.contact, newSecret); resp.status != http.StatusOK {
		t.Errorf("新しい秘密で、ログインできない: %+v", resp)
	}
}

// AUTH-37、AUTH-42、AUTH-39、AUTH-38: 判定の順と、応答。拒否では、秘密も、ログイン状態も、変わらない。ログインの失敗とは、別に数える。
func TestChangeSecretRejections(t *testing.T) {
	e := newChatEnv(t)
	other := e.login(e.alice)
	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`{}`: {http.StatusUnprocessableEntity, "secret_too_short"},
		`{"new":"` + strings.Repeat("a", 129) + `"}`: {http.StatusUnprocessableEntity, "secret_too_long"},
		`{"new":"` + newSecret + `"}`:                {http.StatusBadRequest, "invalid_input"},
	} {
		wantError(t, e.do("PUT", "/api/secret", e.alice, body), want.status, want.code)
	}
	for range 5 {
		// 入力の拒否は、数えない。
		wantError(t, e.changeSecret(e.alice, newSecret, newSecret), http.StatusUnprocessableEntity, "secret_unchanged")
		wantError(t, e.changeSecret(e.alice, "", newSecret), http.StatusUnprocessableEntity, "current_secret_wrong")
	}
	wantError(t, e.changeSecret(e.alice, testSecret, newSecret), http.StatusTooManyRequests, "change_blocked")
	// 利用者ごとに数えるため、別の端末でも、制限される。ログインと、ほかの利用者の変更は、できる。
	wantError(t, e.changeSecret(other, testSecret, newSecret), http.StatusTooManyRequests, "change_blocked")
	e.login(e.alice)
	wantOK(t, e.changeSecret(e.bob, testSecret, newSecret), `{}`)
	wantOK(t, e.do("GET", "/api/session", other, ""), e.alice.profile(t))
}

// AUTH-40: 同じ資格による、同時の完了では、置き換えるのは、1つであり、ほかは、AUTH-34 で拒否する。
// 同じ現在の秘密による、同時の変更では、1つであり、ほかは、照合から、やり直して、AUTH-39 で拒否する。
func TestConcurrentReplacements(t *testing.T) {
	e := newChatEnv(t)
	const n = 5
	run := func(send func(secret string) response, status int, code string) {
		t.Helper()
		responses := make([]response, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Go(func() { responses[i] = send(newSecret + strings.Repeat("x", i)) })
		}
		wg.Wait()
		replaced := 0
		for _, resp := range responses {
			if resp.status == http.StatusOK {
				replaced++
			} else {
				wantError(t, resp, status, code)
			}
		}
		if replaced != 1 {
			t.Errorf("置き換えた数が違う: %d", replaced)
		}
	}
	reset := e.mustApplyReset(e.alice.contact)
	run(func(secret string) response { return e.completeReset(reset, secret) }, http.StatusUnprocessableEntity, "reset_invalid")
	run(func(secret string) response { return e.changeSecret(e.bob, testSecret, secret) }, http.StatusUnprocessableEntity, "current_secret_wrong")
}

// AUTH-32、AUTH-33、CMN-11: 頻度の上限と、判定の順。登録の申し込みと、登録の完了とは、別に数える。
func TestResetLimits(t *testing.T) {
	e := newChatEnv(t)
	// 登録の申し込みを、上限(3回)まで行う。1回は、利用者を登録した時のものである。
	for range 2 {
		wantOK(t, e.apply(e.alice.contact), `{}`)
	}
	wantError(t, e.apply(e.alice.contact), http.StatusTooManyRequests, "rate_limited")
	for range 3 {
		wantError(t, e.applyReset("x"), http.StatusBadRequest, "invalid_input")
		e.mustApplyReset(e.alice.contact)
	}
	reset := e.mustApplyReset(e.bob.contact)
	wantError(t, e.applyReset(e.alice.contact), http.StatusTooManyRequests, "rate_limited")
	for range 20 {
		wantError(t, e.completeReset("x", ""), http.StatusUnprocessableEntity, "reset_invalid")
	}
	wantError(t, e.completeReset(reset, newSecret), http.StatusTooManyRequests, "rate_limited")
	wantError(t, e.do("POST", "/api/users", nobody, `{}`), http.StatusUnprocessableEntity, "confirmation_invalid")
}

// CMN-04、CMN-12、AUTH-28、AUTH-30、CMN-07: 出来事を、種類、送信元、利用者とともに記録する。連絡先、秘密、資格を、記録に書かない。
// 案内を送れなかった場合と、保管先の失敗を含む。
func TestSecretLogs(t *testing.T) {
	e := newChatEnv(t)
	reset := e.mustApplyReset(e.alice.contact)
	bobReset := e.mustApplyReset(e.bob.contact)
	e.log.reset()

	// 記録しない拒否。
	wantError(t, e.completeReset(reset, "x"), http.StatusUnprocessableEntity, "secret_too_short")
	wantError(t, e.completeReset(reset, testSecret), http.StatusUnprocessableEntity, "secret_unchanged")
	wantError(t, e.completeReset(reset+"0", newSecret), http.StatusUnprocessableEntity, "reset_invalid")
	wantError(t, e.changeSecret(e.carol, newSecret, newSecret), http.StatusUnprocessableEntity, "secret_unchanged")
	if got := e.log.String(); got != "" {
		t.Errorf("記録しない拒否を、記録に書いた:\n%s", got)
	}

	wantOK(t, e.completeReset(reset, newSecret), `{}`)
	wantOK(t, e.changeSecret(e.carol, testSecret, newSecret), `{}`)
	for range 5 {
		wantError(t, e.changeSecret(e.carol, "違う", testSecret), http.StatusUnprocessableEntity, "current_secret_wrong")
	}
	wantError(t, e.changeSecret(e.carol, newSecret, testSecret), http.StatusTooManyRequests, "change_blocked")
	// 案内を送れない。どちらも、成功の応答である。
	e.notifier.fail(http.ErrServerClosed)
	wantOK(t, e.applyReset(e.carol.contact), `{}`)
	wantOK(t, e.completeReset(bobReset, newSecret), `{}`)
	// 保管先の失敗。利用者が居るかどうかに依らず、処理の失敗になる。
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.applyReset(e.alice.contact), http.StatusInternalServerError, "internal")
	wantError(t, e.applyReset(newContact(t)), http.StatusInternalServerError, "internal")
	wantError(t, e.completeReset(bobReset, newSecret), http.StatusInternalServerError, "internal")
	wantError(t, e.changeSecret(e.carol, newSecret, testSecret), http.StatusInternalServerError, "internal")

	log := e.log.String()
	want := []string{"level=INFO msg=secret_reset operation=complete_reset source=127.0.0.1 subject=" + e.alice.id + "\n",
		"level=INFO msg=secret_changed operation=change_secret source=127.0.0.1 actor=" + e.carol.id + "\n"}
	for range 5 {
		want = append(want, "level=WARN msg=secret_change_failed operation=change_secret source=127.0.0.1 actor="+e.carol.id+"\n")
	}
	want = append(want,
		"level=WARN msg=secret_change_blocked operation=change_secret source=127.0.0.1 actor="+e.carol.id+"\n",
		"level=ERROR msg=failure operation=apply_reset source=127.0.0.1 error=",
		"level=INFO msg=secret_reset operation=complete_reset source=127.0.0.1 subject="+e.bob.id+"\n",
		"level=ERROR msg=failure operation=complete_reset source=127.0.0.1 subject="+e.bob.id+" error=",
		"level=ERROR msg=failure operation=apply_reset source=127.0.0.1 error=",
		"level=ERROR msg=failure operation=apply_reset source=127.0.0.1 error=",
		"level=ERROR msg=failure operation=complete_reset source=127.0.0.1 error=",
		"level=ERROR msg=failure operation=change_secret source=127.0.0.1 error=",
	)
	lines := strings.SplitAfter(strings.TrimSuffix(log, "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("記録の数が違う: got %d, want %d\n%s", len(lines), len(want), log)
	}
	for i, line := range lines {
		if !strings.Contains(line+"\n", want[i]) {
			t.Errorf("%d 件目が違う:\n got  %s want %s", i+1, line, want[i])
		}
	}
	for name, hidden := range map[string]string{
		"連絡先": e.alice.contact, "以前の秘密": testSecret, "新しい秘密": newSecret, "誤った秘密": "違う",
		"再設定のための資格": reset, "別の、再設定のための資格": bobReset, "ログイン状態の資格": e.carol.token,
	} {
		if strings.Contains(log, hidden) {
			t.Errorf("記録に、%sが含まれている:\n%s", name, log)
		}
	}
}
