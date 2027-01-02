package apptest

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// AUTH-02、AUTH-03: 有効なログイン状態を伴わない、どの場合も、どの操作でも、ほかの判定より先に、同じ応答で拒否する。
func TestLoginRequired(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	loggedOut := e.login(e.alice)
	wantOK(t, e.do("DELETE", "/api/session", loggedOut, ""), `{}`)

	for state, actor := range map[string]user{
		"資格がない":     nobody,
		"形式が正しくない":  nobody.with("x"),
		"大文字":       nobody.with(strings.ToUpper(e.alice.token)),
		"当たらない":     nobody.with(randomHex(t, 32)),
		"利用者を識別する値": nobody.with(e.alice.id),
		"期限を過ぎた":    nobody.with(e.saveSession(e.alice, time.Now().Add(-time.Second))),
		"ログアウトした":   loggedOut,
	} {
		for name, resp := range map[string]response{
			"ログアウト":           e.do("DELETE", "/api/session", actor, ""),
			"ログイン状態を確かめる":     e.do("GET", "/api/session", actor, ""),
			"会話を求める":          e.do("GET", "/api/conversations?partner="+e.bob.handle, actor, ""),
			"会話を求める(居ない相手)":   e.do("GET", "/api/conversations?partner=x", actor, ""),
			"送信":              e.sendTo(actor, e.bob, newUUID(t), "本文"),
			"送信(本文が空)":        e.sendTo(actor, e.bob, newUUID(t), ""),
			"送信(形の誤り)":        e.do("POST", "/api/messages", actor, `{}`),
			"送信(存在しない会話)":     e.sendIn(actor, newUUID(t), newUUID(t), "本文"),
			"履歴":              e.do("GET", "/api/conversations/"+conv+"/messages", actor, ""),
			"履歴(存在しない会話)":     e.do("GET", "/api/conversations/"+newUUID(t)+"/messages", actor, ""),
			"会話の一覧":           e.do("GET", "/api/conversation-list", actor, ""),
			"会話の一覧(正しくない位置)":  e.do("GET", "/api/conversation-list?after=x", actor, ""),
			"一覧の1件分":          e.do("GET", "/api/conversation-list/"+conv, actor, ""),
			"一覧の1件分(存在しない会話)": e.do("GET", "/api/conversation-list/"+newUUID(t), actor, ""),
			"ブロック":            e.blockIn(actor, conv),
			"ブロック(形の誤り)":      e.do("POST", "/api/blocks", actor, `{}`),
			"解除":              e.unblock(actor, e.bob.id),
			"解除(値がない)":        e.do("DELETE", "/api/blocks", actor, ""),
			"ブロックしている相手の一覧":   e.do("GET", "/api/blocks", actor, ""),
			"ブロックしている相手の一覧(正しくない位置)": e.do("GET", "/api/blocks?after=x", actor, ""),
			"配信の接続":             e.do("GET", "/api/stream", actor, ""),
			"秘密の変更":             e.changeSecret(actor, testSecret, newSecret),
			"秘密の変更(形の誤り)":       e.do("PUT", "/api/secret", actor, `{}`),
			"プロフィールの編集":         e.do("PATCH", "/api/profile", actor, `{"displayName":"変えた名前"}`),
			"プロフィールの編集(形の誤り)":   e.do("PATCH", "/api/profile", actor, `{}`),
			"連絡先の変更の申し込み":       e.applyChange(actor, testSecret, newContact(t)),
			"連絡先の変更の申し込み(形の誤り)": e.do("POST", "/api/contact-changes", actor, `{}`),
			"連絡先の確認の完了":         e.confirmChange(actor, randomHex(t, 32)),
			"連絡先の確認の完了(形の誤り)":   e.do("POST", "/api/contact-changes/completion", actor, `{}`),
		} {
			t.Run(state+" "+name, func(t *testing.T) { wantError(t, resp, http.StatusUnauthorized, "login_required") })
		}
	}
	// 拒否した送信は、保管していない。
	msgs, _ := e.history(e.alice, conv, "")
	wantPositions(t, msgs, 1, 1)

	// 読み取れない要求は、資格がなくても、読み取れないことを示す(CMN-10 は、AUTH-03 より先である)。
	wantError(t, e.do("POST", "/api/messages", nobody, `{"body":`), http.StatusBadRequest, "unreadable")
	wantError(t, e.do("POST", "/api/messages", nobody, `{"body":"\ud800"}`), http.StatusUnprocessableEntity, "body_invalid_char")
	// 要求の中で、別の利用者を、要求を行った利用者に指定することは、できない。
	resp, _ := e.send("GET", "/api/session?user="+e.bob.id, e.alice, "", http.Header{"X-Chat-Client": {"1"}, "X-Chat-User": {e.bob.id}})
	wantOK(t, resp, e.alice.profile(t))
}

// CMN-03: 固定のヘッダーがない要求を、AUTH-03 と、読み取りより先に、拒否する。
func TestRequiresClientHeader(t *testing.T) {
	e := newEnv(t)
	for _, target := range []string{"POST /api/registrations", "POST /api/users", "POST /api/session", "DELETE /api/session", "GET /api/session", "POST /api/secret-resets", "POST /api/secret-resets/completion", "PUT /api/secret", "PATCH /api/profile", "POST /api/contact-changes", "POST /api/contact-changes/completion", "GET /api/conversations", "GET /api/conversation-list", "GET /api/conversation-list/x", "POST /api/messages", "POST /api/blocks", "DELETE /api/blocks", "GET /api/blocks", "GET /api/unknown"} {
		method, path, _ := strings.Cut(target, " ")
		resp, _ := e.send(method, path, nobody, `{`, http.Header{})
		wantError(t, resp, http.StatusForbidden, "forbidden")
	}
}

// CNV-02〜04: 完全に一致する識別名だけが、当たる。応答に、連絡先がない。拒否の応答は、どの場合も、同じである。
func TestFindConversationPartner(t *testing.T) {
	e := newChatEnv(t)
	resp := e.do("GET", "/api/conversations?partner="+e.bob.handle, e.alice, "")
	wantOK(t, resp, `{"partner":`+e.bob.profile(t)+`,"conversationId":null,"blocking":false}`)

	wantError(t, e.do("GET", "/api/conversations?partner="+e.alice.handle, e.alice, ""), http.StatusUnprocessableEntity, "partner_is_self")
	for name, partner := range map[string]string{
		"居ない識別名": newHandle(t), "空": "", "識別名の一部": e.bob.handle[:8], "大文字": strings.ToUpper(e.bob.handle),
		"利用者を識別する値": e.bob.id, "連絡先": url.QueryEscape(e.bob.contact), "表示名": url.QueryEscape(e.bob.name),
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("GET", "/api/conversations?partner="+partner, e.alice, ""), http.StatusNotFound, "not_found")
		})
	}
	// 相手の指定がない要求も、見つからないことを示す。
	wantError(t, e.do("GET", "/api/conversations", e.alice, ""), http.StatusNotFound, "not_found")
}

// CNV-07: 会話を求める要求は、利用者ごとに、1時間に30回までである。
func TestFindConversationLimit(t *testing.T) {
	e := newChatEnv(t)
	for range 30 {
		wantError(t, e.do("GET", "/api/conversations", e.alice, ""), http.StatusNotFound, "not_found")
	}
	wantError(t, e.do("GET", "/api/conversations", e.alice, ""), http.StatusTooManyRequests, "rate_limited")
	wantError(t, e.do("GET", "/api/conversations", e.bob, ""), http.StatusNotFound, "not_found")
}

// MSG-20、MSG-21: 送信は、利用者ごとに、1分に60回まで、相手の指定を伴う送信は、1時間に30回までである。
func TestSendMessageLimit(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	for range 29 {
		wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), ""), http.StatusUnprocessableEntity, "body_empty")
	}
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), "本文"), http.StatusTooManyRequests, "rate_limited")

	// 会話の識別子を指定する送信は、MSG-20 の上限まで、受け付ける。
	for range 30 {
		e.mustSendIn(e.alice, conv, "本文")
	}
	wantError(t, e.sendIn(e.alice, conv, newUUID(t), "本文"), http.StatusTooManyRequests, "rate_limited")
	e.mustSendIn(e.bob, conv, "ほかの利用者")
}

// CMN-01、MSG-01〜04、MSG-09: 本文の検証は、端末が検証したかどうかに依らず、要求を、直接送っても、行われる。
func TestBodyValidation(t *testing.T) {
	e := newChatEnv(t)
	rejected := []struct {
		name, body, code string
	}{
		{"長さが 2,001", strings.Repeat("あ", 2001), "body_too_long"},
		{"基本多言語面の外の文字が 2,001 個", strings.Repeat("😀", 2001), "body_too_long"},
		{"U+000D", "a\r\nb", "body_invalid_char"},
		{"U+0000", "a\x00b", "body_invalid_char"},
		{"U+007F", "a\x7fb", "body_invalid_char"},
		{"U+009F", "a\u009fb", "body_invalid_char"},
		{"長さが 0", "", "body_empty"},
		{"空白と改行だけ", " \n\t ", "body_empty"},
		{"U+3000 だけ", "\u3000\u3000", "body_empty"},
		// 複数に当たる本文は、表の上から順に判定する。
		{"長すぎて、制御文字を含む", strings.Repeat("a", 2000) + "\r", "body_too_long"},
		{"制御文字と、空白だけ", " \r ", "body_invalid_char"},
	}
	for _, c := range rejected {
		t.Run(c.name, func(t *testing.T) {
			wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), c.body), http.StatusUnprocessableEntity, c.code)
		})
	}
	// MSG-01: 正しくない並びは、JSON の文字列として表せないため、本体を、直接書く。
	for name, raw := range map[string]string{
		"対にならないサロゲート": `{"partner":"` + e.bob.handle + `","sendId":"` + newUUID(t) + `","body":"a\ud800b"}`,
		"正しくない UTF-8": `{"partner":"` + e.bob.handle + `","sendId":"` + newUUID(t) + `","body":"a` + "\xff" + `b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/messages", e.alice, raw), http.StatusUnprocessableEntity, "body_invalid_char")
		})
	}
	// 拒否した送信は、保管せず、会話も成立させない。
	if got := e.findConversation(e.alice, e.bob.handle); got != "" {
		t.Fatalf("拒否した送信で、会話が成立した: %q", got)
	}

	accepted := map[string]string{
		"長さが 2,000": strings.Repeat("あ", 2000),
		"基本多言語面の外の文字が 2,000 個": strings.Repeat("😀", 2000),
		"改行と、水平タブ":             "a\n\tb",
		"空白のほかに、1文字":           " \n a \n",
		"U+200B だけ":            "\u200b",
		"U+FFFD":               "\ufffd",
		"画面の構造に見える文字":          `<script>alert(1)</script>&amp;"'`,
	}
	for name, body := range accepted {
		t.Run(name, func(t *testing.T) {
			if got := e.mustSendTo(e.alice, e.bob, body); got.Body != body {
				t.Errorf("本文が、受け取った通りでない: 長さ %d", len(got.Body))
			}
		})
	}
	// 保管した本文を、受け取った通りに、履歴で返す。
	msgs, _ := e.history(e.bob, e.findConversation(e.alice, e.bob.handle), "")
	if len(msgs) != len(accepted) {
		t.Fatalf("保管した数が違う: got %d, want %d", len(msgs), len(accepted))
	}
	stored := map[string]bool{}
	for _, msg := range msgs {
		stored[msg.Body] = true
	}
	for name, body := range accepted {
		if !stored[body] {
			t.Errorf("%s の本文が、履歴にない", name)
		}
	}
}

// MSG-10、MSG-11: 送信の形の誤りと、相手が自分自身である送信を、拒否する。判定は、MSG-09、MSG-10、MSG-11、MSG-12、重複の順に行う。
func TestSendShapeAndOrder(t *testing.T) {
	e := newChatEnv(t)
	stranger := newHandle(t)
	sendID := newUUID(t)
	sent := mustMessage(t, e.sendTo(e.alice, e.bob, sendID, "成立させる"))
	conv := sent.ConversationID
	quote := func(s string) string { return `"` + s + `"` }

	invalid := map[string]string{
		"会話と相手の、両方を指定":    `{"conversationId":` + quote(conv) + `,"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"会話も相手も、指定していない":  `{"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"相手を識別する値がない":     `{"partner":` + quote(e.bob.handle) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"相手の識別名がない":       `{"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"会話と、相手を識別する値を指定": `{"conversationId":` + quote(conv) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"本文がない":           `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `}`,
		"本文が null":        `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `,"body":null}`,
		"送信の識別子がない":       `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"body":"a"}`,
		"送信の識別子の形式が正しくない": `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":"not-a-uuid","body":"a"}`,
		"送信の識別子が大文字":      `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(strings.ToUpper(newUUID(t))) + `,"body":"a"}`,
		"送信の識別子が空":        `{"partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":"","body":"a"}`,
		"何も指定していない":       `{}`,
		// MSG-10 は、MSG-11、MSG-12 より先である。
		"形の誤りと、相手が自分自身":   `{"partner":` + quote(e.alice.handle) + `,"partnerId":` + quote(e.alice.id) + `,"body":"a"}`,
		"形の誤りと、居ない相手":     `{"partner":` + quote(stranger) + `,"partnerId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"形の誤りと、存在しない会話":   `{"conversationId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"両方を指定し、会話が存在しない": `{"conversationId":"x","partner":` + quote(e.bob.handle) + `,"partnerId":` + quote(e.bob.id) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
	}
	for name, body := range invalid {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/messages", e.alice, body), http.StatusBadRequest, "invalid_input")
		})
	}

	// MSG-09 は、MSG-10 より先である。
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":""}`), http.StatusUnprocessableEntity, "body_empty")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"conversationId":"x","partner":"y","body":"a\r"}`),
		http.StatusUnprocessableEntity, "body_invalid_char")

	// MSG-11: 相手が、自分自身である。MSG-12(居ない相手)より先に当たるのは、自分自身が、居る利用者であるためである。
	wantError(t, e.sendTo(e.alice, e.alice, newUUID(t), "a"), http.StatusUnprocessableEntity, "partner_is_self")

	// MSG-11、MSG-12 は、重複より先である。保管済みの送信の識別子を添えても、完了を示さない。
	wantError(t, e.sendTo(e.alice, e.alice, sendID, "a"), http.StatusUnprocessableEntity, "partner_is_self")
	wantError(t, e.sendTo(e.alice, user{handle: stranger, id: newUUID(t)}, sendID, "a"), http.StatusNotFound, "not_found")
	wantError(t, e.sendIn(e.alice, newUUID(t), sendID, "a"), http.StatusNotFound, "not_found")

	// 拒否した送信は、保管していない。
	msgs, _ := e.history(e.alice, conv, "")
	wantPositions(t, msgs, 1, 1)
}

// CNV-06、CNV-14、MSG-12、MSG-16: 存在しない会話、参加していない会話、正しくない形式、居ない相手への送信の応答が、
// 状態コードと本体まで、同じである。
func TestNotFoundResponsesAreIdentical(t *testing.T) {
	e := newChatEnv(t)
	stranger := newHandle(t)
	// bob と carol の会話。alice は、参加者でない。
	others := e.mustSendTo(e.bob, e.carol, "alice の参加していない会話").ConversationID
	// alice の会話の識別子を、大文字にしたもの(形式が正しくない)。
	own := e.mustSendTo(e.alice, e.bob, "alice の会話").ConversationID

	responses := map[string]response{
		"送信: 存在しない会話":       e.sendIn(e.alice, newUUID(t), newUUID(t), "本文"),
		"送信: 参加していない会話":     e.sendIn(e.alice, others, newUUID(t), "本文"),
		"送信: 形式が正しくない":      e.sendIn(e.alice, "not-a-uuid", newUUID(t), "本文"),
		"送信: 大文字の識別子":       e.sendIn(e.alice, strings.ToUpper(own), newUUID(t), "本文"),
		"送信: 利用者を識別する値の相手":  e.sendTo(e.alice, user{handle: e.bob.id, id: e.bob.id}, newUUID(t), "本文"),
		"送信: 識別名と値が、別の利用者":  e.sendTo(e.alice, user{handle: e.bob.handle, id: e.carol.id}, newUUID(t), "本文"),
		"送信: 識別名だけが、自分自身":   e.sendTo(e.alice, user{handle: e.alice.handle, id: e.bob.id}, newUUID(t), "本文"),
		"送信: 値だけが、自分自身":     e.sendTo(e.alice, user{handle: e.bob.handle, id: e.alice.id}, newUUID(t), "本文"),
		"送信: 値の形式が正しくない":    e.sendTo(e.alice, user{handle: e.bob.handle, id: "x"}, newUUID(t), "本文"),
		"送信: 居ない相手":         e.sendTo(e.alice, user{handle: stranger, id: newUUID(t)}, newUUID(t), "本文"),
		"履歴: 存在しない会話":       e.do("GET", "/api/conversations/"+newUUID(t)+"/messages", e.alice, ""),
		"履歴: 参加していない会話":     e.do("GET", "/api/conversations/"+others+"/messages", e.alice, ""),
		"履歴: 形式が正しくない":      e.do("GET", "/api/conversations/not-a-uuid/messages", e.alice, ""),
		"履歴: 大文字の識別子":       e.do("GET", "/api/conversations/"+strings.ToUpper(own)+"/messages", e.alice, ""),
		"履歴: 参加していない会話と、起点": e.do("GET", "/api/conversations/"+others+"/messages?before=1", e.alice, ""),
		// MSG-16 は、MSG-17 より先である。
		"履歴: 存在しない会話と、正しくない起点": e.do("GET", "/api/conversations/"+newUUID(t)+"/messages?before=abc", e.alice, ""),
		"一覧の1件分: 存在しない会話":      e.do("GET", "/api/conversation-list/"+newUUID(t), e.alice, ""),
		"一覧の1件分: 参加していない会話":    e.do("GET", "/api/conversation-list/"+others, e.alice, ""),
		"一覧の1件分: 形式が正しくない":     e.do("GET", "/api/conversation-list/not-a-uuid", e.alice, ""),
		"一覧の1件分: 大文字の識別子":      e.do("GET", "/api/conversation-list/"+strings.ToUpper(own), e.alice, ""),
	}
	want := response{status: http.StatusNotFound, body: `{"error":"not_found"}`}
	for name, resp := range responses {
		if resp != want {
			t.Errorf("%s の応答が違う: %d %s", name, resp.status, resp.body)
		}
	}

	// 参加していない会話には、保管していない。
	msgs, _ := e.history(e.bob, others, "")
	wantPositions(t, msgs, 1, 1)
	// 居ない相手との会話は、成立していない。
	wantError(t, e.do("GET", "/api/conversations?partner="+stranger, e.alice, ""), http.StatusNotFound, "not_found")
}

// CMN-04、CMN-12、CMN-02、CMN-07: 出来事を、送信元と、利用者とともに記録する。拒否した要求と、処理に失敗した要求の内容を、
// 記録に書かない。失敗の応答は、符号だけである。
func TestLogs(t *testing.T) {
	e := newChatEnv(t)
	const secret = "記録に書かない本文"
	others := e.mustSendTo(e.bob, e.carol, secret).ConversationID
	e.log.reset()

	// 記録しない拒否。
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), secret+strings.Repeat("a", 2001)), http.StatusUnprocessableEntity, "body_too_long")
	wantError(t, e.sendTo(e.alice, user{handle: newHandle(t), id: newUUID(t)}, newUUID(t), secret), http.StatusNotFound, "not_found")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":"`+secret), http.StatusBadRequest, "unreadable")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":"`+secret+`\ud800"}`), http.StatusUnprocessableEntity, "body_invalid_char")
	if got := e.log.String(); got != "" {
		t.Errorf("記録しない拒否を、記録に書いた:\n%s", got)
	}

	// 記録する出来事。1件が、1行である。
	wantError(t, e.sendTo(nobody.with(e.alice.token+"0"), e.bob, newUUID(t), secret), http.StatusUnauthorized, "login_required")
	wantError(t, e.sendIn(e.alice, others, newUUID(t), secret), http.StatusNotFound, "not_found")
	wantError(t, e.do("GET", "/api/conversations/"+others+"/messages", e.alice, ""), http.StatusNotFound, "not_found")
	wantError(t, e.do("GET", "/api/conversation-list/"+others, e.alice, ""), http.StatusNotFound, "not_found")
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret+"違う"), http.StatusUnauthorized, "login_failed")
	wantError(t, e.loginWith(nobody, newContact(t), testSecret), http.StatusUnauthorized, "login_failed")
	again := e.login(e.alice)
	// 処理に失敗した要求。保管先を閉じて、失敗させる。
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), secret), http.StatusInternalServerError, "internal")
	wantError(t, e.loginWith(nobody, e.alice.contact, testSecret), http.StatusInternalServerError, "internal")

	log := e.log.String()
	lines := strings.Split(strings.TrimSuffix(log, "\n"), "\n")
	want := []string{
		"msg=login_required operation=send_message source=127.0.0.1",
		"msg=conversation_denied operation=send_message source=127.0.0.1 actor=" + e.alice.id,
		"msg=conversation_denied operation=read_history source=127.0.0.1 actor=" + e.alice.id,
		"msg=conversation_denied operation=read_listed_conversation source=127.0.0.1 actor=" + e.alice.id,
		"msg=login_failed operation=login source=127.0.0.1 subject=" + e.alice.id,
		"msg=login_failed operation=login source=127.0.0.1",
		"msg=login_succeeded operation=login source=127.0.0.1 subject=" + e.alice.id,
		"msg=failure operation=send_message source=127.0.0.1 error=",
		"msg=failure operation=login source=127.0.0.1 error=",
	}
	if len(lines) != len(want) {
		t.Fatalf("記録の数が違う: got %d, want %d\n%s", len(lines), len(want), log)
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, "time=") || !strings.Contains(line+"\n", want[i]) || !strings.HasSuffix(want[i], "=") && !strings.HasSuffix(line, want[i]) {
			t.Errorf("%d 件目が違う:\n got  %s\n want %s", i+1, line, want[i])
		}
	}
	for name, hidden := range map[string]string{
		"本文": secret, "連絡先": e.alice.contact, "識別名": e.alice.handle, "相手の識別名": e.bob.handle, "表示名": e.alice.name,
		"秘密": testSecret, "資格": e.alice.token, "新しい資格": again.token,
	} {
		if strings.Contains(log, hidden) {
			t.Errorf("記録に、%sが含まれている:\n%s", name, log)
		}
	}
}
