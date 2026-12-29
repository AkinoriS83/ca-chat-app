package apptest

import (
	"encoding/json/v2"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const testSecret = "正しい秘密 correct horse"

// newContact は、実行ごとに異なる連絡先を返す。
func newContact(t *testing.T) string { return "user-" + randomHex(t, 8) + "@example.com" }

// newHandle は、実行ごとに異なる識別名を返す。
func newHandle(t *testing.T) string { return "u_" + randomHex(t, 8) }

// jsonBody は、項目の組を、本体にする。
func jsonBody(t *testing.T, fields map[string]string) string {
	t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (e *env) apply(contact string) response {
	e.t.Helper()
	return e.do("POST", "/api/registrations", nobody, jsonBody(e.t, map[string]string{"contact": contact}))
}

func (e *env) complete(confirmation, handle, name, secret string) response {
	e.t.Helper()
	return e.do("POST", "/api/users", nobody, jsonBody(e.t, map[string]string{
		"confirmation": confirmation, "handle": handle, "displayName": name, "secret": secret,
	}))
}

// mustApply は、申し込みが、受け付けられることを確かめて、案内の行き先から、確認のための資格を読む。
func (e *env) mustApply(contact string) string {
	e.t.Helper()
	wantOK(e.t, e.apply(contact), `{}`)
	confirmation, found := strings.CutPrefix(e.notifier.last(e.t, contact).link, "http://localhost:8080/#confirm=")
	if !found || confirmation == "" {
		e.t.Fatalf("行き先の形が違う")
	}
	return confirmation
}

// wantOK は、成功の応答の、本体の全体を確かめる。
func wantOK(t *testing.T, resp response, body string) {
	t.Helper()
	if resp.status != http.StatusOK || resp.body != body {
		t.Errorf("応答が違う: got %d %s, want 200 %s", resp.status, resp.body, body)
	}
}

// AUTH-08、AUTH-11、AUTH-15、AUTH-18: 申し込みから、登録の完了まで。完了の後の、同じ資格と、同じ連絡先の扱い。
func TestRegistration(t *testing.T) {
	e := newEnv(t)
	contact, handle := newContact(t), newHandle(t)
	applied := e.apply(strings.ToUpper(contact))
	wantOK(t, applied, `{}`)
	first := e.mustApply(contact)
	if left := time.Until(e.notifier.last(t, contact).expiresAt); left > 24*time.Hour || left < 24*time.Hour-time.Minute {
		t.Errorf("有効期限が違う: 残り %v", left)
	}

	// 再びの申し込みで、先の資格は、使えなくなる。
	confirmation := e.mustApply(contact)
	wantError(t, e.complete(first, handle, "名前", testSecret), http.StatusUnprocessableEntity, "confirmation_invalid")

	// 項目の誤りは、すべて示す。資格は、使えるままである(AUTH-16)。
	resp := e.complete(confirmation, "Ab", "", strings.Repeat("a", 14))
	want := `{"error":"profile_invalid","fields":{"handle":"too_short","displayName":"empty","secret":"too_short"}}`
	if resp.status != http.StatusUnprocessableEntity || resp.body != want {
		t.Errorf("応答が違う: %d %s", resp.status, resp.body)
	}

	// 登録の完了によっては、ログイン状態を与えない。成功した応答を、確かめる。
	completed, header := e.send("POST", "/api/users", nobody, jsonBody(t, map[string]string{
		"confirmation": confirmation, "handle": handle, "displayName": "<b>名前</b>", "secret": testSecret,
	}), http.Header{"X-Chat-Client": {"1"}})
	wantOK(t, completed, `{}`)
	if len(header.Values("Set-Cookie")) != 0 {
		t.Errorf("登録の完了の応答で、Cookie を設定した")
	}
	user, stored, found, err := e.store.FindByContact(t.Context(), domain.RestoreContact(contact))
	if err != nil || !found {
		t.Fatalf("利用者が、居ない: %v", err)
	}
	if user.Handle.String() != handle || user.DisplayName.String() != "<b>名前</b>" {
		t.Errorf("利用者が違う")
	}
	// AUTH-18: 保管する値に、秘密が、そのままの形でない。
	if s := stored.String(); strings.Contains(s, testSecret) || !strings.HasPrefix(s, "$argon2id$") {
		t.Errorf("保管する値の形が違う")
	}

	// 使用済みの資格。
	wantError(t, e.complete(confirmation, newHandle(t), "名前", testSecret), http.StatusUnprocessableEntity, "confirmation_invalid")
	// 上限(AUTH-13)が、ほかの連絡先に、及ばない。
	other := e.mustApply(newContact(t))
	// AUTH-16 を、AUTH-17 より先に判定する。使われている識別名でも、項目の誤りを示す。
	resp = e.complete(other, handle, "名前", strings.Repeat("a", 14))
	if want := `{"error":"profile_invalid","fields":{"secret":"too_short"}}`; resp.status != http.StatusUnprocessableEntity || resp.body != want {
		t.Errorf("応答が違う: %d %s", resp.status, resp.body)
	}
	// AUTH-17: 識別名が、使われている。別の識別名で、同じ資格のまま、完了できる。
	wantError(t, e.complete(other, handle, "名前", testSecret), http.StatusConflict, "handle_taken")
	wantOK(t, e.complete(other, newHandle(t), "名前", testSecret), `{}`)
}

// AUTH-08、AUTH-09: 登録済みの連絡先での申し込みの応答は、登録済みでない場合と、状態コードと本体まで、同じである。
func TestApplyAlreadyRegistered(t *testing.T) {
	e := newEnv(t)
	contact := newContact(t)
	wantOK(t, e.complete(e.mustApply(contact), newHandle(t), "名前", testSecret), `{}`)
	fresh, registered := e.apply(newContact(t)), e.apply(contact)
	if fresh != registered {
		t.Errorf("応答を、区別できる: %+v と %+v", fresh, registered)
	}
	if link := e.notifier.last(t, contact).link; link != "" {
		t.Errorf("登録済みの連絡先に、確認の案内を送った")
	}
}

// LNG-07: 添えられた値は、案内の言語を選ぶためにだけ使う。どの値でも、応答は同じであり、記録に、値が現れない。
func TestApplyLanguage(t *testing.T) {
	e := newEnv(t)
	const hidden = "himitsu-language"
	applyIn := func(contact, language string) response {
		return e.do("POST", "/api/registrations", nobody, `{"contact":"`+contact+`","language":`+language+`}`)
	}
	for language, want := range map[string]domain.Language{
		`"ja"`: domain.Japanese(), `"en"`: domain.English(),
		`"` + hidden + `"`: domain.English(), `"ja-JP"`: domain.English(), `null`: domain.English(), `1`: domain.English(),
		`["` + hidden + `"]`: domain.English(), `{"ja":"` + hidden + `"}`: domain.English(),
	} {
		contact := newContact(t)
		wantOK(t, applyIn(contact, language), `{}`)
		if got := e.notifier.last(t, contact).lang; got != want {
			t.Errorf("%s: 案内の言語が違う: %+v", language, got)
		}
	}

	// 記録に書く、拒否と失敗でも、値は現れない。
	contact := newContact(t)
	for range 3 {
		wantOK(t, applyIn(contact, `"`+hidden+`"`), `{}`)
	}
	wantError(t, applyIn(contact, `"`+hidden+`"`), http.StatusTooManyRequests, "rate_limited")
	e.notifier.err = http.ErrServerClosed
	wantError(t, applyIn(newContact(t), `"`+hidden+`"`), http.StatusInternalServerError, "internal")
	if log := e.log.String(); strings.Count(log, "\n") != 2 || strings.Contains(log, hidden) {
		t.Errorf("記録が違う:\n%s", log)
	}
}

// AUTH-15: 資格が無効である、どの場合も、応答が同じである。
func TestConfirmationInvalidResponsesAreIdentical(t *testing.T) {
	e := newEnv(t)
	used := newContact(t)
	usedConfirmation := e.mustApply(used)
	wantOK(t, e.complete(usedConfirmation, newHandle(t), "名前", testSecret), `{}`)

	// 期限を過ぎた申し込みと、登録済みの連絡先の申し込みを、保管先に、直接作る。
	random := strings.NewReader(randomHex(t, 32))
	save := func(contact string, expiresAt time.Time) string {
		token, err := domain.NewToken(random)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.store.SaveApplication(t.Context(), domain.RestoreContact(contact), token.Hash(), expiresAt); err != nil {
			t.Fatal(err)
		}
		return token.Reveal()
	}
	expired := save(newContact(t), time.Now().Add(-time.Second))
	registered := save(used, time.Now().Add(time.Hour))

	for name, body := range map[string]string{
		"ない":        `{}`,
		"形式が正しくない":  jsonBody(t, map[string]string{"confirmation": "x"}),
		"大文字":       jsonBody(t, map[string]string{"confirmation": strings.ToUpper(usedConfirmation)}),
		"当たらない":     jsonBody(t, map[string]string{"confirmation": randomHex(t, 32)}),
		"使用済み":      jsonBody(t, map[string]string{"confirmation": usedConfirmation}),
		"期限を過ぎた":    jsonBody(t, map[string]string{"confirmation": expired}),
		"連絡先が、登録済み": jsonBody(t, map[string]string{"confirmation": registered}),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/users", nobody, body), http.StatusUnprocessableEntity, "confirmation_invalid")
		})
	}
}

// AUTH-11、AUTH-17: 同時の完了で、作られる利用者は、1人である。
func TestConcurrentCompletion(t *testing.T) {
	const n = 5
	// run は、n 個の完了を、同時に送り、完了した数と、ほかの応答を返す。
	run := func(e *env, confirmation, handle func(i int) string) (completed int, others []response) {
		responses := make([]response, n)
		var wg sync.WaitGroup
		for i := range n {
			c, h := confirmation(i), handle(i)
			wg.Go(func() { responses[i] = e.complete(c, h, "名前", testSecret) })
		}
		wg.Wait()
		for _, resp := range responses {
			if resp.status == http.StatusOK {
				completed++
			} else {
				others = append(others, resp)
			}
		}
		return completed, others
	}
	t.Run("同じ資格", func(t *testing.T) {
		e := newEnv(t)
		c := e.mustApply(newContact(t))
		completed, others := run(e, func(int) string { return c }, func(int) string { return newHandle(t) })
		if completed != 1 {
			t.Errorf("完了した数が違う: %d", completed)
		}
		for _, resp := range others {
			wantError(t, resp, http.StatusUnprocessableEntity, "confirmation_invalid")
		}
	})
	t.Run("同じ識別名", func(t *testing.T) {
		e := newEnv(t)
		h := newHandle(t)
		completed, others := run(e, func(int) string { return e.mustApply(newContact(t)) }, func(int) string { return h })
		if completed != 1 {
			t.Errorf("完了した数が違う: %d", completed)
		}
		for _, resp := range others {
			wantError(t, resp, http.StatusConflict, "handle_taken")
		}
	})
}

// CMN-11、AUTH-12〜14: 頻度の上限と、判定の順。
func TestRegistrationLimits(t *testing.T) {
	e := newEnv(t)
	contact := newContact(t)
	for range 3 {
		// 形式が正しくない申し込みは、数えない。
		wantError(t, e.apply("x"), http.StatusBadRequest, "invalid_input")
		e.mustApply(contact)
	}
	wantError(t, e.apply(contact), http.StatusTooManyRequests, "rate_limited")
	// 上限は、連絡先が登録済みかどうかに依らず、申し込みの前に当たる。先の資格は、使えるままである。
	confirmation := strings.TrimPrefix(e.notifier.last(t, contact).link, "http://localhost:8080/#confirm=")

	for range 19 {
		wantError(t, e.do("POST", "/api/users", nobody, `{}`), http.StatusUnprocessableEntity, "confirmation_invalid")
	}
	wantOK(t, e.complete(confirmation, newHandle(t), "名前", testSecret), `{}`)
	wantError(t, e.do("POST", "/api/users", nobody, `{}`), http.StatusTooManyRequests, "rate_limited")

	log := e.log.String()
	if strings.Count(log, "msg=rate_limited") != 2 || strings.Count(log, "\n") != 2 || strings.Count(log, "source=127.0.0.1") != 2 {
		t.Errorf("記録が違う:\n%s", log)
	}
}

// AUTH-08、CMN-07、CMN-04: 案内を送れなかった場合と、保管先の失敗。記録に、入力を含めない。
func TestRegistrationFailures(t *testing.T) {
	e := newEnv(t)
	contact, handle := newContact(t), newHandle(t)
	confirmation := e.mustApply(contact)
	e.notifier.err = http.ErrServerClosed
	wantError(t, e.apply(contact), http.StatusInternalServerError, "internal")
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.apply(contact), http.StatusInternalServerError, "internal")
	wantError(t, e.complete(confirmation, handle, "記録に書かない名前", testSecret), http.StatusInternalServerError, "internal")

	log := e.log.String()
	if strings.Count(log, "msg=failure") != 3 || strings.Count(log, "\n") != 3 {
		t.Errorf("記録の数が違う:\n%s", log)
	}
	for name, hidden := range map[string]string{"連絡先": contact, "識別名": handle, "表示名": "記録に書かない名前", "秘密": testSecret, "資格": confirmation} {
		if strings.Contains(log, hidden) {
			t.Errorf("記録に、%sが含まれている:\n%s", name, log)
		}
	}
}
