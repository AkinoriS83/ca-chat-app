package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// CNV-02: 会話を求める。資格は、Cookie から、相手は、問い合わせの引数から取り出す。
func TestFindConversation(t *testing.T) {
	f := newFixture(t)
	partner := inport.ProfileOutput{ID: "id-bob", Handle: "bob", DisplayName: "<b>ボブ"}
	const partnerJSON = `{"id":"id-bob","handle":"bob","displayName":"<b>ボブ"}`
	f.find.out = inport.FindConversationOutput{Partner: partner, Established: true, ConversationID: convID}
	rec := f.do(as(request("GET", "/api/conversations?partner=bob", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"partner":`+partnerJSON+`,"conversationId":"`+convID+`","blocking":false}`)
	if f.find.in != (inport.FindConversationInput{Caller: callerOf("alice"), Partner: "bob"}) {
		t.Errorf("入力が違う: %+v", f.find.in)
	}

	// 成立していない場合は、null を返す(拒否ではない)。相手をブロックしていることも、示す。
	f.find.out = inport.FindConversationOutput{Partner: partner, Blocking: true}
	rec = f.do(as(request("GET", "/api/conversations?partner=%E3%83%9C%E3%83%96", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"partner":`+partnerJSON+`,"conversationId":null,"blocking":true}`)
	if f.find.in.Partner != "ボブ" {
		t.Errorf("相手が違う: %q", f.find.in.Partner)
	}

	// 資格と、相手の指定がない要求も、判定せずに、口へ渡す。
	f.do(request("GET", "/api/conversations", ""))
	if f.find.calls != 3 || f.find.in != (inport.FindConversationInput{Caller: callerOf("")}) {
		t.Errorf("指定がない要求の入力が違う: %d回 %+v", f.find.calls, f.find.in)
	}
}

// MSG-05: 送信。本体の項目を、形式を確かめずに、口へ渡す。値が null の項目と、ない項目は、指定がないものとして渡す。
func TestSendMessage(t *testing.T) {
	f := newFixture(t)
	f.send.out = inport.MessageOutput{
		ConversationID: convID,
		Position:       12,
		Sender:         "alice",
		// 協定世界時でない基準の時刻。ミリ秒の末尾が、0 である。
		SentAt: time.Date(2026, 12, 27, 21, 30, 45, 120000000, time.FixedZone("JST", 9*60*60)),
		Body:   "こんにちは\n<b>&\"😀",
	}
	body := `{"conversationId":"` + convID + `","partner":"bob","partnerId":"id-bob","sendId":"` + sendID + `","body":"  こんにちは\n"}`
	rec := f.do(as(request("POST", "/api/messages", body), "alice"))
	wantJSON(t, rec, http.StatusOK,
		`{"conversationId":"`+convID+`","position":12,"senderId":"alice","sentAt":"2026-12-27T12:30:45.120Z","body":"こんにちは\n<b>&\"😀"}`)
	if f.send.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.send.in.Caller)
	}
	wantPtr(t, "conversationId", f.send.in.ConversationID, ptr(convID))
	wantPtr(t, "partner", f.send.in.Partner, ptr("bob"))
	wantPtr(t, "partnerId", f.send.in.PartnerID, ptr("id-bob"))
	wantPtr(t, "sendId", f.send.in.SendID, ptr(sendID))
	wantPtr(t, "body", f.send.in.Body, ptr("  こんにちは\n"))

	cases := []struct {
		name, body                                       string
		conversationID, partner, partnerID, sendID, text *string
	}{
		{name: "項目がない", body: `{}`},
		{name: "値が null", body: `{"conversationId":null,"partner":null,"partnerId":null,"sendId":null,"body":null}`},
		{name: "本体が null", body: `null`},
		{name: "長さが 0 の値", body: `{"conversationId":"","partner":"","partnerId":"","sendId":"","body":""}`,
			conversationID: ptr(""), partner: ptr(""), partnerID: ptr(""), sendID: ptr(""), text: ptr("")},
		{name: "形式が正しくない値", body: `{"conversationId":"x","sendId":"y","body":"\u0000"}`,
			conversationID: ptr("x"), sendID: ptr("y"), text: ptr("\x00")},
		{name: "知らない項目", body: `{"senderId":"bob","extra":{"a":[1,null]},"body":"a"}`, text: ptr("a")},
		{name: "名前の大文字と小文字が違う項目", body: `{"Body":"a","SENDID":"b"}`},
		{name: "エスケープの形で表した、サロゲートの対", body: `{"body":"\ud83d\ude00"}`, text: ptr("😀")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			rec := f.do(as(request("POST", "/api/messages", c.body), "alice"))
			if rec.Code != http.StatusOK || f.send.calls != 1 {
				t.Fatalf("口へ渡していない: 状態コード %d、呼び出し %d回", rec.Code, f.send.calls)
			}
			wantPtr(t, "conversationId", f.send.in.ConversationID, c.conversationID)
			wantPtr(t, "partner", f.send.in.Partner, c.partner)
			wantPtr(t, "partnerId", f.send.in.PartnerID, c.partnerID)
			wantPtr(t, "sendId", f.send.in.SendID, c.sendID)
			wantPtr(t, "body", f.send.in.Body, c.text)
		})
	}
}

// 送信の日時は、ミリ秒が 0 の場合も、ミリ秒までの形で表す。
func TestSentAtFormat(t *testing.T) {
	f := newFixture(t)
	f.send.out = inport.MessageOutput{SentAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
	rec := f.do(as(request("POST", "/api/messages", `{}`), "alice"))
	if !strings.Contains(rec.Body.String(), `"sentAt":"2026-01-02T03:04:05.000Z"`) {
		t.Errorf("送信の日時の形が違う: %s", rec.Body.String())
	}
}

// MSG-15: 履歴。会話の識別子は、経路から、起点は、問い合わせの引数から取り出す。
func TestReadHistory(t *testing.T) {
	f := newFixture(t)
	at := time.Date(2026, 12, 27, 12, 0, 0, 5000000, time.UTC)
	f.history.out = inport.ReadHistoryOutput{
		Messages: []inport.MessageOutput{
			{ConversationID: convID, Position: 1, Sender: "alice", SentAt: at, Body: "1件目"},
			{ConversationID: convID, Position: 2, Sender: "bob", SentAt: at.Add(time.Second), Body: "2件目"},
		},
		HasMore: true,
	}
	rec := f.do(as(request("GET", "/api/conversations/"+convID+"/messages?before=51", ""), "bob"))
	wantJSON(t, rec, http.StatusOK, `{"messages":[`+
		`{"conversationId":"`+convID+`","position":1,"senderId":"alice","sentAt":"2026-12-27T12:00:00.005Z","body":"1件目"},`+
		`{"conversationId":"`+convID+`","position":2,"senderId":"bob","sentAt":"2026-12-27T12:00:01.005Z","body":"2件目"}`+
		`],"hasMore":true}`)
	if f.history.in.Caller != callerOf("bob") || f.history.in.ConversationID != convID {
		t.Errorf("入力が違う: %+v", f.history.in)
	}
	wantPtr(t, "before", f.history.in.Before, ptr("51"))

	// 起点の指定がない。メッセージがない場合も、並びは、空の配列で表す。
	f.history.out = inport.ReadHistoryOutput{}
	rec = f.do(as(request("GET", "/api/conversations/not-a-uuid/messages", ""), "bob"))
	wantJSON(t, rec, http.StatusOK, `{"messages":[],"hasMore":false}`)
	if f.history.in.ConversationID != "not-a-uuid" {
		t.Errorf("形式を確かめずに、渡していない: %q", f.history.in.ConversationID)
	}
	wantPtr(t, "before", f.history.in.Before, nil)

	// 長さが 0 の起点は、指定があるものとして渡す。
	f.do(as(request("GET", "/api/conversations/"+convID+"/messages?before=", ""), "bob"))
	wantPtr(t, "before", f.history.in.Before, ptr(""))
}

// 定めた経路のほかの /api/ は、方式が違う要求を含めて、見つからないことを示す。口を、呼ばない。
func TestUnknownAPIPath(t *testing.T) {
	f := newFixture(t)
	for _, c := range []struct{ method, target string }{
		{"GET", "/api/"},
		{"GET", "/api/unknown"},
		{"GET", "/api/messages"},
		{"PUT", "/api/messages"},
		{"DELETE", "/api/messages"},
		{"POST", "/api/conversations"},
		{"POST", "/api/conversations/" + convID + "/messages"},
		{"GET", "/api/conversations/"},
		{"GET", "/api/conversations/" + convID},
		{"GET", "/api/conversations/" + convID + "/messages/1"},
		{"POST", "/api/conversation-list"},
		{"GET", "/api/conversation-list/"},
		{"POST", "/api/conversation-list/" + convID},
		{"GET", "/api/conversation-list/" + convID + "/x"},
		{"PUT", "/api/blocks"},
		{"DELETE", "/api/blocks/id-bob"},
		{"POST", "/api/stream"},
		{"GET", "/api/stream/x"},
		{"GET", "/api/registrations"},
		{"GET", "/api/users"},
		{"PUT", "/api/session"},
		{"GET", "/api/session/x"},
		{"GET", "/api/secret-resets"},
		{"PUT", "/api/secret-resets/completion"},
		{"POST", "/api/secret"},
		{"GET", "/api/profile"},
		{"PUT", "/api/profile"},
		{"GET", "/api/contact-changes"},
		{"PUT", "/api/contact-changes/completion"},
	} {
		rec := f.do(as(request(c.method, c.target, ""), "alice"))
		t.Run(c.method+" "+c.target, func(t *testing.T) { wantError(t, rec, http.StatusNotFound, "not_found") })
	}
	if f.portCalls() != 0 {
		t.Errorf("口を呼んだ: %d回", f.portCalls())
	}
}

// 拒否の理由と、状態コード、符号の対応。応答の本体は、符号だけである(CMN-02)。
func TestRejectionResponses(t *testing.T) {
	cases := []struct {
		reason inport.Reason
		status int
		code   string
	}{
		{inport.ReasonCrossOrigin, 403, "forbidden"},
		{inport.ReasonUnreadable, 400, "unreadable"},
		{inport.ReasonLoginRequired, 401, "login_required"},
		{inport.ReasonRateLimited, 429, "rate_limited"},
		{inport.ReasonBodyInvalidChar, 422, "body_invalid_char"},
		{inport.ReasonBodyTooLong, 422, "body_too_long"},
		{inport.ReasonBodyEmpty, 422, "body_empty"},
		{inport.ReasonInvalidInput, 400, "invalid_input"},
		{inport.ReasonPartnerIsSelf, 422, "partner_is_self"},
		{inport.ReasonNotFound, 404, "not_found"},
		{inport.ReasonBlocking, 409, "blocking"},
		{inport.ReasonSendRefused, 403, "send_refused"},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			f := newFixture(t)
			// 包まれた拒否も、拒否として扱う。
			err := fmt.Errorf("包んだ: %w", inport.Rejection{Reason: c.reason})
			f.failConversationPorts(err)
			for _, r := range conversationRequests("bob") {
				wantError(t, f.do(r), c.status, c.code)
			}
			if got := f.log.String(); got != "" {
				t.Errorf("拒否を、記録に書いた: %s", got)
			}
		})
	}
}

// CMN-07、CMN-02、CMN-12: 処理の失敗は、符号だけの応答にする。ユースケースが記録しているため、もう1度、記録しない。
func TestFailureResponses(t *testing.T) {
	f := newFixture(t)
	err := fmt.Errorf("usecase: 保管できなかった: %w", errInjected)
	f.failConversationPorts(err)
	for _, r := range conversationRequests("bob") {
		wantError(t, f.do(r), http.StatusInternalServerError, "internal")
	}
	if got := f.log.String(); got != "" {
		t.Errorf("ユースケースが記録した失敗を、もう1度、記録に書いた: %s", got)
	}
}

// CMN-12、CMN-04: 定めていない理由の拒否は、ハンドラーの中で起きた失敗であり、送信元とともに、記録に書く。
// 要求の本体と、取り出した値は、書かない。
func TestUnknownReasonIsFailure(t *testing.T) {
	const secret = "secretvalue"
	for _, reason := range []inport.Reason{0, 999} {
		f := newFixture(t)
		err := inport.Rejection{Reason: reason}
		f.failConversationPorts(err)
		for _, r := range conversationRequests(secret) {
			wantError(t, f.do(r), http.StatusInternalServerError, "internal")
		}
		log := f.log.String()
		if strings.Count(log, "\n") != 6 || strings.Count(log, "source="+testSource) != 6 {
			t.Errorf("記録が違う:\n%s", log)
		}
		if strings.Contains(log, secret) {
			t.Errorf("要求の本体か、取り出した値を、記録に書いた:\n%s", log)
		}
	}
}

// failConversationPorts は、会話に関わる口の、どれにも、err を返させる。
func (f *fixture) failConversationPorts(err error) {
	f.find.err, f.send.err, f.history.err, f.list.err, f.listed.err, f.subscribe.err = err, err, err, err, err, err
}

// conversationRequests は、会話に関わる要求の、それぞれ。どの項目にも、value を入れる。
func conversationRequests(value string) []*http.Request {
	return []*http.Request{
		as(request("GET", "/api/conversations?partner="+value, ""), value),
		as(request("POST", "/api/messages", `{"body":"`+value+`","sendId":"`+value+`"}`), value),
		as(request("GET", "/api/conversations/"+value+"/messages?before="+value, ""), value),
		as(request("GET", "/api/conversation-list?after="+value, ""), value),
		as(request("GET", "/api/conversation-list/"+value, ""), value),
		as(request("GET", "/api/stream?x="+value, ""), value),
	}
}

// CMN-04: 拒否した要求の本文を、記録に書かない。読み取れない要求を含む。
func TestRejectedBodyIsNotLogged(t *testing.T) {
	const secret = "記録に書かない文字列"
	f := newFixture(t)
	f.send.err = inport.Rejection{Reason: inport.ReasonBodyTooLong}
	for _, body := range []string{
		`{"body":"` + secret + `"}`,
		`{"body":"` + secret + "\xff" + `"}`,
		`{"body":"` + secret + `\ud800"}`,
		`{"body":"` + secret,
		`{"body":"` + secret + `","body":"` + secret + `"}`,
		`{"body":["` + secret + `"]}`,
	} {
		rec := f.do(as(request("POST", "/api/messages", body), "alice"))
		if rec.Code < 400 || rec.Code >= 500 {
			t.Errorf("拒否になっていない: %d", rec.Code)
		}
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("応答に、本文が含まれている: %s", rec.Body.String())
		}
	}
	if log := f.log.String(); log != "" {
		t.Errorf("拒否を、記録に書いた:\n%s", log)
	}
}
