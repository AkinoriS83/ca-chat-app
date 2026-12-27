package apptest

import (
	"net/http"
	"strings"
	"testing"
)

// AUTH-03: 名乗りがない要求と、居ない利用者を名乗る要求を、どの操作でも、ほかの判定より先に、拒否する。
func TestUnknownActor(t *testing.T) {
	e := newEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	// 「alice」は、このテストの、偽の実装には、居ない。
	for _, actor := range []string{"", e.stranger, "alice", strings.ToUpper(e.alice)} {
		requests := map[string]response{
			"会話を求める":           e.do("GET", "/api/conversations?partner="+e.bob, actor, ""),
			"会話を求める(相手が、自分自身)": e.do("GET", "/api/conversations?partner="+actor, actor, ""),
			"会話を求める(居ない相手)":    e.do("GET", "/api/conversations?partner="+e.stranger, actor, ""),
			"送信":               e.sendTo(actor, e.bob, newUUID(t), "本文"),
			"送信(本文が空)":         e.sendTo(actor, e.bob, newUUID(t), ""),
			"送信(本文が長すぎる)":      e.sendTo(actor, e.bob, newUUID(t), strings.Repeat("a", 2001)),
			"送信(形の誤り)":         e.do("POST", "/api/messages", actor, `{}`),
			"送信(存在しない会話)":      e.sendIn(actor, newUUID(t), newUUID(t), "本文"),
			"履歴":               e.do("GET", "/api/conversations/"+conv+"/messages", actor, ""),
			"履歴(存在しない会話)":      e.do("GET", "/api/conversations/"+newUUID(t)+"/messages", actor, ""),
			"履歴(起点の形式が正しくない)":  e.do("GET", "/api/conversations/"+conv+"/messages?before=abc", actor, ""),
			"配信の接続":            e.do("GET", "/api/stream?user="+actor, "", ""),
		}
		for name, resp := range requests {
			t.Run(name+" 名乗り="+actor, func(t *testing.T) { wantError(t, resp, http.StatusUnauthorized, "unknown_user") })
		}
	}
	// 拒否した送信は、保管していない。
	msgs, _ := e.history(e.alice, conv, "")
	wantPositions(t, msgs, 1, 1)

	// 読み取れない要求は、名乗りがなくても、読み取れないことを示す(CMN-10 は、AUTH-03 より先である)。
	wantError(t, e.do("POST", "/api/messages", "", `{"body":`), http.StatusBadRequest, "unreadable")
	wantError(t, e.do("POST", "/api/messages", "", `{"body":"\ud800"}`), http.StatusUnprocessableEntity, "body_invalid_char")
}

// CNV-03、CNV-04: 相手が、自分自身である場合と、居ない場合の、会話を求める要求を、拒否する。
func TestFindConversationRejections(t *testing.T) {
	e := newEnv(t)
	wantError(t, e.do("GET", "/api/conversations?partner="+e.alice, e.alice, ""), http.StatusUnprocessableEntity, "partner_is_self")
	for _, partner := range []string{e.stranger, "", "bob", strings.ToUpper(e.bob)} {
		wantError(t, e.do("GET", "/api/conversations?partner="+partner, e.alice, ""), http.StatusNotFound, "not_found")
	}
	// 相手の指定がない要求も、見つからないことを示す。
	wantError(t, e.do("GET", "/api/conversations", e.alice, ""), http.StatusNotFound, "not_found")
}

// CMN-01、MSG-01〜04、MSG-09: 本文の検証は、端末が検証したかどうかに依らず、要求を、直接送っても、行われる。
func TestBodyValidation(t *testing.T) {
	e := newEnv(t)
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
		"対にならないサロゲート": `{"partnerId":"` + e.bob + `","sendId":"` + newUUID(t) + `","body":"a\ud800b"}`,
		"正しくない UTF-8": `{"partnerId":"` + e.bob + `","sendId":"` + newUUID(t) + `","body":"a` + "\xff" + `b"}`,
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/messages", e.alice, raw), http.StatusUnprocessableEntity, "body_invalid_char")
		})
	}
	// 拒否した送信は、保管せず、会話も成立させない。
	if got := e.findConversation(e.alice, e.bob); got != "" {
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
	msgs, _ := e.history(e.bob, e.findConversation(e.alice, e.bob), "")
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
	e := newEnv(t)
	sendID := newUUID(t)
	sent := mustMessage(t, e.sendTo(e.alice, e.bob, sendID, "成立させる"))
	conv := sent.ConversationID
	quote := func(s string) string { return `"` + s + `"` }

	invalid := map[string]string{
		"会話と相手の、両方を指定":    `{"conversationId":` + quote(conv) + `,"partnerId":` + quote(e.bob) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"会話も相手も、指定していない":  `{"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"本文がない":           `{"partnerId":` + quote(e.bob) + `,"sendId":` + quote(newUUID(t)) + `}`,
		"本文が null":        `{"partnerId":` + quote(e.bob) + `,"sendId":` + quote(newUUID(t)) + `,"body":null}`,
		"送信の識別子がない":       `{"partnerId":` + quote(e.bob) + `,"body":"a"}`,
		"送信の識別子の形式が正しくない": `{"partnerId":` + quote(e.bob) + `,"sendId":"not-a-uuid","body":"a"}`,
		"送信の識別子が大文字":      `{"partnerId":` + quote(e.bob) + `,"sendId":` + quote(strings.ToUpper(newUUID(t))) + `,"body":"a"}`,
		"送信の識別子が空":        `{"partnerId":` + quote(e.bob) + `,"sendId":"","body":"a"}`,
		"何も指定していない":       `{}`,
		// MSG-10 は、MSG-11、MSG-12 より先である。
		"形の誤りと、相手が自分自身":   `{"partnerId":` + quote(e.alice) + `,"body":"a"}`,
		"形の誤りと、居ない相手":     `{"partnerId":` + quote(e.stranger) + `,"body":"a"}`,
		"形の誤りと、存在しない会話":   `{"conversationId":` + quote(newUUID(t)) + `,"body":"a"}`,
		"両方を指定し、会話が存在しない": `{"conversationId":"x","partnerId":` + quote(e.bob) + `,"sendId":` + quote(newUUID(t)) + `,"body":"a"}`,
	}
	for name, body := range invalid {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/messages", e.alice, body), http.StatusBadRequest, "invalid_input")
		})
	}

	// MSG-09 は、MSG-10 より先である。
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":""}`), http.StatusUnprocessableEntity, "body_empty")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"conversationId":"x","partnerId":"y","body":"a\r"}`),
		http.StatusUnprocessableEntity, "body_invalid_char")

	// MSG-11: 相手が、自分自身である。MSG-12(居ない相手)より先に当たるのは、自分自身が、居る利用者であるためである。
	wantError(t, e.sendTo(e.alice, e.alice, newUUID(t), "a"), http.StatusUnprocessableEntity, "partner_is_self")

	// MSG-11、MSG-12 は、重複より先である。保管済みの送信の識別子を添えても、完了を示さない。
	wantError(t, e.sendTo(e.alice, e.alice, sendID, "a"), http.StatusUnprocessableEntity, "partner_is_self")
	wantError(t, e.sendTo(e.alice, e.stranger, sendID, "a"), http.StatusNotFound, "not_found")
	wantError(t, e.sendIn(e.alice, newUUID(t), sendID, "a"), http.StatusNotFound, "not_found")

	// 拒否した送信は、保管していない。
	msgs, _ := e.history(e.alice, conv, "")
	wantPositions(t, msgs, 1, 1)
}

// CNV-06、MSG-12、MSG-16: 存在しない会話、参加していない会話、正しくない形式、居ない相手への送信の応答が、
// 状態コードと本体まで、同じである。
func TestNotFoundResponsesAreIdentical(t *testing.T) {
	e := newEnv(t)
	// bob と carol の会話。alice は、参加者でない。
	others := e.mustSendTo(e.bob, e.carol, "alice の参加していない会話").ConversationID
	// alice の会話の識別子を、大文字にしたもの(形式が正しくない)。
	own := e.mustSendTo(e.alice, e.bob, "alice の会話").ConversationID

	responses := map[string]response{
		"送信: 存在しない会話":       e.sendIn(e.alice, newUUID(t), newUUID(t), "本文"),
		"送信: 参加していない会話":     e.sendIn(e.alice, others, newUUID(t), "本文"),
		"送信: 形式が正しくない":      e.sendIn(e.alice, "not-a-uuid", newUUID(t), "本文"),
		"送信: 大文字の識別子":       e.sendIn(e.alice, strings.ToUpper(own), newUUID(t), "本文"),
		"送信: 居ない相手":         e.sendTo(e.alice, e.stranger, newUUID(t), "本文"),
		"履歴: 存在しない会話":       e.do("GET", "/api/conversations/"+newUUID(t)+"/messages", e.alice, ""),
		"履歴: 参加していない会話":     e.do("GET", "/api/conversations/"+others+"/messages", e.alice, ""),
		"履歴: 形式が正しくない":      e.do("GET", "/api/conversations/not-a-uuid/messages", e.alice, ""),
		"履歴: 大文字の識別子":       e.do("GET", "/api/conversations/"+strings.ToUpper(own)+"/messages", e.alice, ""),
		"履歴: 参加していない会話と、起点": e.do("GET", "/api/conversations/"+others+"/messages?before=1", e.alice, ""),
		// MSG-16 は、MSG-17 より先である。
		"履歴: 存在しない会話と、正しくない起点": e.do("GET", "/api/conversations/"+newUUID(t)+"/messages?before=abc", e.alice, ""),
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
	wantError(t, e.do("GET", "/api/conversations?partner="+e.stranger, e.alice, ""), http.StatusNotFound, "not_found")
}

// CMN-04、CMN-02、CMN-07: 拒否した要求と、処理に失敗した要求の本文を、記録に書かない。失敗の応答は、符号だけである。
func TestLogsHaveNoBodies(t *testing.T) {
	e := newEnv(t)
	const secret = "記録に書かない本文"

	// 拒否した要求。
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), secret+strings.Repeat("a", 2001)), http.StatusUnprocessableEntity, "body_too_long")
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), secret+"\r"), http.StatusUnprocessableEntity, "body_invalid_char")
	wantError(t, e.sendTo(e.alice, e.stranger, newUUID(t), secret), http.StatusNotFound, "not_found")
	wantError(t, e.sendTo("", e.bob, newUUID(t), secret), http.StatusUnauthorized, "unknown_user")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":"`+secret), http.StatusBadRequest, "unreadable")
	wantError(t, e.do("POST", "/api/messages", e.alice, `{"body":"`+secret+`\ud800"}`), http.StatusUnprocessableEntity, "body_invalid_char")
	if got := e.log.String(); got != "" {
		t.Errorf("拒否を、記録に書いた:\n%s", got)
	}

	// 処理に失敗した要求。保管先を閉じて、保管を失敗させる。
	if err := e.store.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), secret), http.StatusInternalServerError, "internal")
	wantError(t, e.do("GET", "/api/conversations?partner="+e.bob, e.alice, ""), http.StatusInternalServerError, "internal")
	wantError(t, e.do("GET", "/api/conversations/"+newUUID(t)+"/messages", e.alice, ""), http.StatusInternalServerError, "internal")

	log := e.log.String()
	if got := strings.Count(log, "要求の処理に、失敗した"); got != 3 {
		t.Errorf("失敗を、記録に書いた回数が違う: got %d, want 3\n%s", got, log)
	}
	for _, hidden := range []string{secret, e.alice, e.bob} {
		if strings.Contains(log, hidden) {
			t.Errorf("記録に、要求の内容が含まれている(%s):\n%s", hidden, log)
		}
	}
}
