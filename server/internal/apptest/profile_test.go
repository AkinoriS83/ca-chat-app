package apptest

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// edit は、プロフィールを編集する。値が空の項目は、伴わない。
func (e *env) edit(actor user, handle, name string) response {
	e.t.Helper()
	fields := map[string]string{}
	if handle != "" {
		fields["handle"] = handle
	}
	if name != "" {
		fields["displayName"] = name
	}
	return e.do("PATCH", "/api/profile", actor, jsonBody(e.t, fields))
}

// applyChange は、連絡先の変更を申し込み、案内の送信の終わりを待つ。
func (e *env) applyChange(actor user, current, contact string) response {
	e.t.Helper()
	resp := e.do("POST", "/api/contact-changes", actor, jsonBody(e.t, map[string]string{"current": current, "contact": contact, "language": "ja"}))
	e.waitDetached()
	return resp
}

// mustApplyChange は、申し込みが、受け付けられることを確かめて、案内の行き先から、変更のための資格を読む。
func (e *env) mustApplyChange(actor user, contact string) string {
	e.t.Helper()
	wantOK(e.t, e.applyChange(actor, testSecret, contact), `{}`)
	change, found := strings.CutPrefix(e.notifier.last(e.t, contact).link, "http://localhost:8080/#contact=")
	if !found || change == "" {
		e.t.Fatalf("行き先の形が違う")
	}
	return change
}

func (e *env) confirmChange(actor user, change string) response {
	e.t.Helper()
	return e.do("POST", "/api/contact-changes/completion", actor, jsonBody(e.t, map[string]string{"change": change}))
}

// AUTH-43、AUTH-44: 伴う項目だけが変わり、変更後のプロフィールが、応答と、その後の要求に現れる。応答に、連絡先がない。
func TestEditProfile(t *testing.T) {
	e := newChatEnv(t)
	old, edited := e.alice.handle, e.alice
	edited.handle = newHandle(t)
	wantOK(t, e.edit(e.alice, edited.handle, ""), edited.profile(t))
	edited.name = "<b>新しい名前</b>"
	wantOK(t, e.edit(e.alice, "", edited.name), edited.profile(t))
	wantOK(t, e.edit(e.alice, edited.handle, edited.name), edited.profile(t))
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), edited.profile(t))
	resp := e.do("GET", "/api/conversations?partner="+edited.handle, e.bob, "")
	wantOK(t, resp, `{"partner":`+edited.profile(t)+`,"conversationId":null,"blocking":false}`)

	// 以前の識別名では、特定できず、ほかの利用者が使える。別の利用者は、編集できない。
	wantError(t, e.do("GET", "/api/conversations?partner="+old, e.bob, ""), http.StatusNotFound, "not_found")
	carol := e.carol
	carol.handle = old
	body := `{"handle":"` + old + `","id":"` + e.bob.id + `"}`
	wantOK(t, e.do("PATCH", "/api/profile", e.carol, body), carol.profile(t))
	wantOK(t, e.do("GET", "/api/session", e.bob, ""), e.bob.profile(t))
}

// AUTH-45〜48: 拒否の応答と、判定の順。拒否では、変わらない。
func TestEditProfileRejections(t *testing.T) {
	e := newChatEnv(t)
	long := strings.Repeat("あ", 200)
	wantError(t, e.do("PATCH", "/api/profile", e.alice, `{}`), http.StatusBadRequest, "invalid_input")
	for body, want := range map[string]string{
		`{"handle":"ab"}`:                   `{"handle":"too_short"}`,
		`{"handle":"Abc","displayName":""}`: `{"handle":"invalid_char","displayName":"empty"}`,
		`{"handle":"` + e.bob.handle + `","displayName":"` + long + `"}`: `{"displayName":"too_long"}`,
	} {
		resp := e.do("PATCH", "/api/profile", e.alice, body)
		if want := `{"error":"profile_invalid","fields":` + want + `}`; resp.status != http.StatusUnprocessableEntity || resp.body != want {
			t.Errorf("応答が違う: %d %s", resp.status, resp.body)
		}
	}
	wantError(t, e.edit(e.alice, e.bob.handle, "新しい名前"), http.StatusConflict, "handle_taken")
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))
	// 5回を終えている。20回までは、上限に当たらない。
	for range 15 {
		wantOK(t, e.edit(e.alice, e.alice.handle, ""), e.alice.profile(t))
	}
	wantError(t, e.do("PATCH", "/api/profile", e.alice, `{}`), http.StatusTooManyRequests, "rate_limited")
	wantOK(t, e.edit(e.bob, e.bob.handle, ""), e.bob.profile(t))
}

// AUTH-43、AUTH-48、AUTH-17: 同じ識別名を求める、同時の編集と、登録の完了のうち、通るのは、1つである。
func TestConcurrentSameHandle(t *testing.T) {
	e := newChatEnv(t)
	handle, confirmation := newHandle(t), e.mustApply(newContact(t))
	responses := make([]response, 4)
	var wg sync.WaitGroup
	for i, actor := range []user{e.alice, e.bob, e.carol} {
		wg.Go(func() { responses[i] = e.edit(actor, handle, "") })
	}
	wg.Go(func() { responses[3] = e.complete(confirmation, handle, "名前", testSecret) })
	wg.Wait()
	wantOneOK(t, responses, http.StatusConflict, "handle_taken")
}

// wantOneOK は、1つだけが成功し、ほかが、すべて、同じ拒否であることを確かめる。
func wantOneOK(t *testing.T, responses []response, status int, code string) {
	t.Helper()
	succeeded := 0
	for _, resp := range responses {
		if resp.status == http.StatusOK {
			succeeded++
		} else {
			wantError(t, resp, status, code)
		}
	}
	if succeeded != 1 {
		t.Errorf("成功した数が違う: %d", succeeded)
	}
}

// MSG-06、MSG-12、AUTH-43: 相手が識別名を変えた後と、別の利用者が、その識別名を使い始めた後の、相手を指定する送信は、
// 見つからないとして拒否され、どちらにも届かない。
func TestSendAfterPartnerHandleChanged(t *testing.T) {
	e := newChatEnv(t)
	bobStream, carolStream := e.stream(e.bob), e.stream(e.carol)
	moved := e.bob
	moved.handle = newHandle(t)
	wantOK(t, e.edit(e.bob, moved.handle, ""), moved.profile(t))
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), "以前の識別名へ"), http.StatusNotFound, "not_found")
	if resp := e.edit(e.carol, e.bob.handle, ""); resp.status != http.StatusOK {
		t.Fatalf("以前の識別名を、使えない: %+v", resp)
	}
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), "別の利用者の識別名へ"), http.StatusNotFound, "not_found")

	// どちらも、次に受け取るのは、新しい識別名での送信である。
	toBob := e.mustSendTo(e.alice, moved, "新しい識別名へ")
	if got := receive(t, bobStream); got != toBob {
		t.Errorf("拒否した送信が、届いた: %+v", got)
	}
	toCarol := e.mustSendTo(e.alice, user{id: e.carol.id, handle: e.bob.handle}, "carol へ")
	if got := receive(t, carolStream); got != toCarol {
		t.Errorf("拒否した送信が、届いた: %+v", got)
	}
}

// AUTH-49、AUTH-09、AC-9: 新しい連絡先が、利用者の連絡先である場合と、ない場合の応答は、状態コードと本体まで、同じである。
// 案内は、ない場合にだけ、新しい連絡先へ送る。申し込みだけでは、何も変わらない。どちらの場合も、以前の資格は、使えなくなる。
func TestApplyContactChange(t *testing.T) {
	e := newChatEnv(t)
	absent, applied := newContact(t), newContact(t)
	e.mustApply(applied)
	for _, tt := range []struct {
		name, contact string
		sent          int
	}{
		{"利用者の連絡先でない", absent, 1}, {"登録を完了していない", applied, 2},
		{"ほかの利用者の連絡先", e.bob.contact, 1}, {"自分の連絡先", e.alice.contact, 1},
	} {
		previous := e.mustApplyChange(e.alice, newContact(t))
		if resp := e.applyChange(e.alice, testSecret, strings.ToUpper(tt.contact)); resp != (response{status: http.StatusOK, body: `{}`}) {
			t.Errorf("%s場合の応答が違う: %+v", tt.name, resp)
		}
		// 登録の時の、確認の案内を含む数である。
		if got := e.notifier.count(tt.contact); got != tt.sent {
			t.Errorf("%s場合の、案内の数が違う: %d", tt.name, got)
		}
		wantError(t, e.confirmChange(e.alice, previous), http.StatusUnprocessableEntity, "contact_change_invalid")
	}
	sent := e.notifier.last(t, absent)
	if left := time.Until(sent.expiresAt); left > time.Hour || left < time.Hour-time.Minute || sent.lang != domain.Japanese() {
		t.Errorf("案内が違う: 残り %v、%+v", left, sent.lang)
	}
	wantOK(t, e.do("GET", "/api/session", e.alice, ""), e.alice.profile(t))
	e.login(e.alice)
}

// AUTH-51、AUTH-34: 完了すると、新しい連絡先が、ログインと、再設定の申し込みでの連絡先になり、以前の連絡先は、誰のものでもなくなる。
// 秘密と、ログイン状態は、変わらず、配信の接続も、閉じない。以前の連絡先へ送った、再設定の案内の資格は、使えなくなる。
func TestContactChange(t *testing.T) {
	e := newChatEnv(t)
	other, stream := e.login(e.alice), e.stream(e.alice)
	newOne := newContact(t)
	first := e.mustApplyChange(e.alice, newOne)
	change := e.mustApplyChange(e.alice, newOne)
	reset := e.mustApplyReset(e.alice.contact)
	wantError(t, e.confirmChange(e.alice, first), http.StatusUnprocessableEntity, "contact_change_invalid")
	wantError(t, e.confirmChange(e.bob, change), http.StatusUnprocessableEntity, "contact_change_invalid")

	// 申し込んだ端末と、異なる端末で、完了してよい。拒否の後も、資格を使える。
	resp, header := e.send("POST", "/api/contact-changes/completion", other, jsonBody(t, map[string]string{"change": change}), http.Header{"X-Chat-Client": {"1"}})
	wantOK(t, resp, `{}`)
	if len(header.Values("Set-Cookie")) != 0 {
		t.Errorf("確認の完了の応答で、Cookie を変えた")
	}
	wantError(t, e.confirmChange(e.alice, change), http.StatusUnprocessableEntity, "contact_change_invalid")
	wantError(t, e.completeReset(reset, newSecret), http.StatusUnprocessableEntity, "reset_invalid")

	for _, device := range []user{e.alice, other} {
		wantOK(t, e.do("GET", "/api/session", device, ""), e.alice.profile(t))
	}
	sent := e.mustSendTo(e.bob, e.alice, "変更の後")
	if got := receive(t, stream); got != sent {
		t.Errorf("配信の接続が、変わった: %+v", got)
	}
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret), http.StatusUnauthorized, "login_failed")
	if resp := e.loginWith(nobody, newOne, testSecret); resp.status != http.StatusOK {
		t.Errorf("新しい連絡先で、ログインできない: %+v", resp)
	}
	before := e.notifier.count(e.alice.contact)
	wantOK(t, e.applyReset(e.alice.contact), `{}`)
	if e.notifier.count(e.alice.contact) != before {
		t.Error("以前の連絡先へ、再設定の案内を送った")
	}
	e.mustApplyReset(newOne)
	// 以前の連絡先で、登録できる。
	wantOK(t, e.complete(e.mustApply(e.alice.contact), newHandle(t), "名前", testSecret), `{}`)
}

// AUTH-57: 資格が無効である、どの場合も、応答が同じである。
func TestContactChangeInvalidResponsesAreIdentical(t *testing.T) {
	e := newChatEnv(t)
	used := e.mustApplyChange(e.alice, newContact(t))
	wantOK(t, e.confirmChange(e.alice, used), `{}`)
	foreign := e.mustApplyChange(e.bob, newContact(t))
	check := func(name, change string) {
		t.Helper()
		if resp := e.confirmChange(e.alice, change); resp != (response{status: http.StatusUnprocessableEntity, body: `{"error":"contact_change_invalid"}`}) {
			t.Errorf("%s: 応答が違う: %+v", name, resp)
		}
	}
	wantError(t, e.do("POST", "/api/contact-changes/completion", e.alice, `{}`), http.StatusUnprocessableEntity, "contact_change_invalid")
	check("形式が正しくない", "x")
	check("当たらない", randomHex(t, 32))
	check("使用済み", used)
	check("ほかの利用者の申し込み", foreign)
	check("再設定のための資格", e.mustApplyReset(e.carol.contact))
	check("確認のための資格", e.mustApply(newContact(t)))
	check("ログイン状態の資格", e.alice.token)

	// 期限を過ぎた申し込みと、使われている連絡先への申し込みは、保管先に、直接作る。
	save := func(contact string, expiresAt time.Time) string {
		token, err := domain.NewToken(strings.NewReader(randomHex(t, 32)))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.store.SaveContactChange(t.Context(), domain.UserID(e.alice.id), domain.RestoreContact(contact), token.Hash(), expiresAt); err != nil {
			t.Fatal(err)
		}
		return token.Reveal()
	}
	check("期限を過ぎた", save(newContact(t), time.Now().Add(-time.Second)))
	check("ほかの利用者の連絡先", save(e.bob.contact, time.Now().Add(time.Hour)))
	valid := e.mustApplyChange(e.alice, newContact(t))
	check("大文字", strings.ToUpper(valid))

	// 変更のための資格を、ほかの種類の資格として、使えない。
	wantError(t, e.completeReset(valid, newSecret), http.StatusUnprocessableEntity, "reset_invalid")
	wantError(t, e.complete(valid, newHandle(t), "名前", testSecret), http.StatusUnprocessableEntity, "confirmation_invalid")
	wantError(t, e.do("GET", "/api/session", nobody.with(valid), ""), http.StatusUnauthorized, "login_required")
	wantOK(t, e.confirmChange(e.alice, valid), `{}`)
}

// AUTH-51、AUTH-57、AUTH-15: 同じ資格による、同時の完了と、同じ連絡先を、利用者の連絡先にする、同時の要求のうち、通るのは、1つである。
func TestConcurrentContactChanges(t *testing.T) {
	e := newChatEnv(t)
	change := e.mustApplyChange(e.alice, newContact(t))
	responses := make([]response, 5)
	var wg sync.WaitGroup
	for i := range responses {
		wg.Go(func() { responses[i] = e.confirmChange(e.alice, change) })
	}
	wg.Wait()
	wantOneOK(t, responses, http.StatusUnprocessableEntity, "contact_change_invalid")

	contact := newContact(t)
	confirmation, handle := e.mustApply(contact), newHandle(t)
	actors := []user{e.alice, e.bob, e.carol}
	changes := make([]string, len(actors))
	for i, actor := range actors {
		changes[i] = e.mustApplyChange(actor, contact)
	}
	responses = make([]response, len(actors))
	var registered response
	for i, actor := range actors {
		wg.Go(func() { responses[i] = e.confirmChange(actor, changes[i]) })
	}
	wg.Go(func() { registered = e.complete(confirmation, handle, "名前", testSecret) })
	wg.Wait()
	if registered.status != http.StatusOK {
		wantError(t, registered, http.StatusUnprocessableEntity, "confirmation_invalid")
		wantOneOK(t, responses, http.StatusUnprocessableEntity, "contact_change_invalid")
		return
	}
	for _, resp := range responses {
		wantError(t, resp, http.StatusUnprocessableEntity, "contact_change_invalid")
	}
}

// AUTH-52〜56、AUTH-38、CMN-11: 判定の順、頻度の上限と、秘密の変更と合わせて数える、照合の失敗。
func TestContactChangeRejections(t *testing.T) {
	e := newChatEnv(t)
	contact := newContact(t)
	for body, want := range map[string]struct {
		status int
		code   string
	}{
		`{}`:                              {http.StatusUnprocessableEntity, "contact_invalid"},
		`{"current":"x","contact":"a@b"}`: {http.StatusUnprocessableEntity, "contact_invalid"},
		`{"contact":"` + contact + `"}`:   {http.StatusBadRequest, "invalid_input"},
	} {
		wantError(t, e.do("POST", "/api/contact-changes", e.alice, body), want.status, want.code)
	}
	// 照合に失敗した申し込みは、宛先ごとの上限に、数えない。上限は、別の利用者の申し込みにも及ぶ。
	for range 4 {
		wantError(t, e.applyChange(e.alice, "", contact), http.StatusUnprocessableEntity, "current_secret_wrong")
	}
	e.mustApplyChange(e.alice, contact)
	e.mustApplyChange(e.alice, contact)
	e.mustApplyChange(e.bob, contact)
	wantError(t, e.applyChange(e.alice, testSecret, contact), http.StatusTooManyRequests, "rate_limited")

	// 成功で 0 に戻った後の、2つの操作での失敗を、合わせて数える。
	for range 2 {
		wantError(t, e.applyChange(e.alice, "違う", contact), http.StatusUnprocessableEntity, "current_secret_wrong")
		wantError(t, e.changeSecret(e.alice, "違う", newSecret), http.StatusUnprocessableEntity, "current_secret_wrong")
	}
	wantError(t, e.applyChange(e.alice, "違う", contact), http.StatusUnprocessableEntity, "current_secret_wrong")
	wantError(t, e.applyChange(e.alice, testSecret, contact), http.StatusTooManyRequests, "change_blocked")
	wantError(t, e.changeSecret(e.alice, testSecret, newSecret), http.StatusTooManyRequests, "change_blocked")
	e.login(e.alice)

	// AUTH-56 は、AUTH-57 より先である。照合の制限は、確認の完了を、妨げない。
	change := e.mustApplyChange(e.carol, newContact(t))
	for range 19 {
		wantError(t, e.confirmChange(e.carol, "x"), http.StatusUnprocessableEntity, "contact_change_invalid")
	}
	wantOK(t, e.confirmChange(e.carol, change), `{}`)
	wantError(t, e.confirmChange(e.carol, "x"), http.StatusTooManyRequests, "rate_limited")
}

// CMN-04、CMN-12、CMN-07、AUTH-49: 出来事を、種類、送信元、利用者とともに記録する。連絡先、識別名、表示名、秘密、資格を、記録に書かない。
// 案内を送れなかった場合と、保管先の失敗を含む。
func TestProfileLogs(t *testing.T) {
	e := newChatEnv(t)
	handle, contact, another := newHandle(t), newContact(t), newContact(t)
	const name = "記録に書かない名前"
	e.log.reset()

	// 記録しない拒否。
	wantError(t, e.edit(e.alice, e.bob.handle, name), http.StatusConflict, "handle_taken")
	wantError(t, e.do("PATCH", "/api/profile", e.alice, `{}`), http.StatusBadRequest, "invalid_input")
	wantError(t, e.applyChange(e.alice, testSecret, contact+"@"), http.StatusUnprocessableEntity, "contact_invalid")
	if got := e.log.String(); got != "" {
		t.Errorf("記録しない拒否を、記録に書いた:\n%s", got)
	}

	if resp := e.edit(e.alice, handle, name); resp.status != http.StatusOK {
		t.Fatalf("編集できない: %+v", resp)
	}
	change := e.mustApplyChange(e.alice, contact)
	wantError(t, e.confirmChange(e.bob, change), http.StatusUnprocessableEntity, "contact_change_invalid")
	wantOK(t, e.confirmChange(e.alice, change), `{}`)
	// 送らない場合の記録は、送る場合と、同じである。
	wantOK(t, e.applyChange(e.alice, testSecret, e.bob.contact), `{}`)
	for range 5 {
		wantError(t, e.applyChange(e.alice, "違う", another), http.StatusUnprocessableEntity, "current_secret_wrong")
	}
	wantError(t, e.applyChange(e.alice, testSecret, another), http.StatusTooManyRequests, "change_blocked")
	// 案内を送れない。成功の応答である。
	e.notifier.fail(http.ErrServerClosed)
	wantOK(t, e.applyChange(e.carol, testSecret, another), `{}`)
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.edit(e.alice, handle, name), http.StatusInternalServerError, "internal")
	wantError(t, e.applyChange(e.alice, testSecret, another), http.StatusInternalServerError, "internal")
	wantError(t, e.confirmChange(e.alice, change), http.StatusInternalServerError, "internal")

	line := func(level, kind, operation string, actor user) string {
		return "level=" + level + " msg=" + kind + " operation=" + operation + " source=127.0.0.1 actor=" + actor.id
	}
	want := []string{
		line("INFO", "profile_changed", "edit_profile", e.alice) + "\n",
		line("INFO", "contact_change_applied", "apply_contact_change", e.alice) + "\n",
		line("WARN", "contact_change_invalid", "confirm_contact_change", e.bob) + "\n",
		line("INFO", "contact_replaced", "confirm_contact_change", e.alice) + "\n",
		line("INFO", "contact_change_applied", "apply_contact_change", e.alice) + "\n",
	}
	for range 5 {
		want = append(want, line("WARN", "contact_change_failed", "apply_contact_change", e.alice)+"\n")
	}
	want = append(want,
		line("WARN", "contact_change_blocked", "apply_contact_change", e.alice)+"\n",
		line("INFO", "contact_change_applied", "apply_contact_change", e.carol)+"\n",
		line("ERROR", "failure", "apply_contact_change", e.carol)+" error=",
		"level=ERROR msg=failure operation=edit_profile source=127.0.0.1 error=",
		"level=ERROR msg=failure operation=apply_contact_change source=127.0.0.1 error=",
		"level=ERROR msg=failure operation=confirm_contact_change source=127.0.0.1 error=",
	)
	log := e.log.String()
	lines := strings.SplitAfter(strings.TrimSuffix(log, "\n"), "\n")
	if len(lines) != len(want) {
		t.Fatalf("記録の数が違う: got %d, want %d\n%s", len(lines), len(want), log)
	}
	for i, got := range lines {
		if !strings.Contains(got+"\n", want[i]) {
			t.Errorf("%d 件目が違う:\n got  %s want %s", i+1, got, want[i])
		}
	}
	for label, hidden := range map[string]string{
		"以前の連絡先": e.alice.contact, "新しい連絡先": contact, "別の連絡先": another, "ほかの利用者の連絡先": e.bob.contact,
		"以前の識別名": e.alice.handle, "新しい識別名": handle, "使われている識別名": e.bob.handle, "表示名": name,
		"秘密": testSecret, "誤った秘密": "違う", "変更のための資格": change, "ログイン状態の資格": e.alice.token,
	} {
		if strings.Contains(log, hidden) {
			t.Errorf("記録に、%sが含まれている:\n%s", label, log)
		}
	}
}
