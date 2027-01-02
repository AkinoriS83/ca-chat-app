package apptest

import (
	"encoding/json/v2"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// blockTo は、相手を、識別名と、識別する値で指定する形で、ブロックする。
func (e *env) blockTo(actor, partner user) response {
	e.t.Helper()
	return e.do("POST", "/api/blocks", actor, jsonBody(e.t, map[string]string{"partner": partner.handle, "partnerId": partner.id}))
}

// blockIn は、会話を指定する形で、ブロックする。
func (e *env) blockIn(actor user, conversationID string) response {
	e.t.Helper()
	return e.do("POST", "/api/blocks", actor, jsonBody(e.t, map[string]string{"conversationId": conversationID}))
}

// unblock は、相手を識別する値を指定して、ブロックを解除する。
func (e *env) unblock(actor user, partnerID string) response {
	e.t.Helper()
	return e.do("DELETE", "/api/blocks?partnerId="+url.QueryEscape(partnerID), actor, "")
}

// saveBlock は、ブロックした時点を指定して、ブロックを、保管の操作で、直接保管する。要求には、頻度の上限がある(BLK-02)。
func (e *env) saveBlock(blocker, blocked user, at time.Time) {
	e.t.Helper()
	if err := e.store.Block(e.t.Context(), domain.UserID(blocker.id), domain.UserID(blocked.id), at); err != nil {
		e.t.Fatal(err)
	}
}

// blockedJSON は、ブロックしている相手の一覧の1件の、応答の形を返す。
func blockedJSON(t *testing.T, partner user, showsHandle bool) string {
	t.Helper()
	if showsHandle {
		return partner.profile(t)
	}
	data, err := json.Marshal(partner.name)
	if err != nil {
		t.Fatal(err)
	}
	return `{"id":"` + partner.id + `","handle":null,"displayName":` + string(data) + `}`
}

// wantBlocked は、ブロックしている相手の一覧が、want の並びだけであり、続きが残っていないことを確かめる。
func (e *env) wantBlocked(actor user, want ...string) {
	e.t.Helper()
	wantOK(e.t, e.do("GET", "/api/blocks", actor, ""), `{"partners":[`+strings.Join(want, ",")+`],"next":null}`)
}

// BLK-01、BLK-06、BLK-10: 2つの形でブロックし、一覧に、新しい順に示し、解除すると、除かれる。識別名は、会話が成立しており、かつ、
// 相手からブロックされていない場合に限り、示す。ブロックした時点と、連絡先は、示さない。ブロックと解除を、記録しない。
func TestBlock(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "ブロックの前").ConversationID
	e.wantBlocked(e.alice)
	e.log.reset()

	wantOK(t, e.blockIn(e.alice, conv), `{}`)
	e.wantBlocked(e.alice, blockedJSON(t, e.bob, true))
	wantOK(t, e.blockTo(e.alice, e.carol), `{}`)
	both := []string{blockedJSON(t, e.carol, false), blockedJSON(t, e.bob, true)}
	e.wantBlocked(e.alice, both...)
	// 既にブロックしている相手へのブロックは、どちらの形でも、何も変えない。並びも、変わらない。
	wantOK(t, e.blockIn(e.alice, conv), `{}`)
	wantOK(t, e.blockTo(e.alice, e.bob), `{}`)
	e.wantBlocked(e.alice, both...)
	// 相手の一覧には、現れない。
	e.wantBlocked(e.bob)
	e.wantBlocked(e.carol)

	// 自分をブロックしている相手を、会話の識別子で、ブロックできる。双方がブロックしている間は、互いに、識別名を示さない。
	wantOK(t, e.blockIn(e.bob, conv), `{}`)
	e.wantBlocked(e.bob, blockedJSON(t, e.alice, false))
	e.wantBlocked(e.alice, blockedJSON(t, e.carol, false), blockedJSON(t, e.bob, false))
	// 会話と、メッセージは、残る。双方が、一覧と、履歴を、取得できる。
	for _, actor := range []user{e.alice, e.bob} {
		msgs, _ := e.history(actor, conv, "")
		wantPositions(t, msgs, 1, 1)
		listed, _ := mustList(t, e.do("GET", "/api/conversation-list", actor, ""))
		wantConversations(t, listed, conv)
	}

	// 解除は、自分のブロックだけを消す。相手もブロックしている場合も、応答は、同じであり、相手のブロックは、残る。
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	e.wantBlocked(e.alice, blockedJSON(t, e.carol, false))
	e.wantBlocked(e.bob, blockedJSON(t, e.alice, true))
	wantOK(t, e.unblock(e.alice, e.carol.id), `{}`)
	wantOK(t, e.unblock(e.bob, e.alice.id), `{}`)
	e.wantBlocked(e.alice)
	e.wantBlocked(e.bob)

	if got := e.log.String(); got != "" {
		t.Errorf("ブロックと、解除を、記録に書いた:\n%s", got)
	}
	// 解除の後は、再び、ブロックできる。
	wantOK(t, e.blockTo(e.bob, e.alice), `{}`)
}

// BLK-03、BLK-04: 形の誤りと、自分自身を、拒否する。BLK-03 は、BLK-04、BLK-05 より先である。
func TestBlockRejections(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	for name, fields := range map[string]map[string]string{
		"両方":           {"conversationId": conv, "partner": e.bob.handle, "partnerId": e.bob.id},
		"どちらもない":       {},
		"相手を識別する値がない":  {"partner": e.bob.handle},
		"識別名がない":       {"partnerId": e.bob.id},
		"自分自身の、形の誤り":   {"partner": e.alice.handle},
		"居ない相手の、形の誤り":  {"partner": newHandle(t)},
		"存在しない会話と、識別名": {"conversationId": newUUID(t), "partner": e.bob.handle},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("POST", "/api/blocks", e.alice, jsonBody(t, fields)), http.StatusBadRequest, "invalid_input")
		})
	}
	wantError(t, e.blockTo(e.alice, e.alice), http.StatusUnprocessableEntity, "partner_is_self")
	e.wantBlocked(e.alice)
}

// BLK-05、BLK-07、CMN-12: 見つからないことを示す応答は、どの場合も、状態コードと本体まで、同じである。相手が、要求を行った利用者を
// ブロックしている場合だけを、ブロックの関係による拒否として記録し、記録に、相手を識別する値を、含めない。
func TestBlockNotFoundResponsesAreIdentical(t *testing.T) {
	e := newChatEnv(t)
	own := e.mustSendTo(e.alice, e.bob, "alice の会話").ConversationID
	others := e.mustSendTo(e.bob, e.carol, "alice の参加していない会話").ConversationID
	// bob(会話が成立している)と、carol(成立していない)が、alice をブロックしている。
	wantOK(t, e.blockIn(e.bob, own), `{}`)
	wantOK(t, e.blockTo(e.carol, e.alice), `{}`)
	e.log.reset()

	want := response{status: http.StatusNotFound, body: `{"error":"not_found"}`}
	check := func(responses map[string]response) {
		t.Helper()
		for name, resp := range responses {
			if resp != want {
				t.Errorf("%s の応答が違う: %d %s", name, resp.status, resp.body)
			}
		}
	}
	check(map[string]response{
		"ブロック: 居ない相手":        e.blockTo(e.alice, user{handle: newHandle(t), id: newUUID(t)}),
		"ブロック: 識別名と値が、別の利用者": e.blockTo(e.alice, user{handle: e.bob.handle, id: e.carol.id}),
		"ブロック: 値の形式が正しくない":   e.blockTo(e.alice, user{handle: e.bob.handle, id: "x"}),
		"ブロック: 識別名の形式が正しくない": e.blockTo(e.alice, user{handle: strings.ToUpper(e.bob.handle), id: e.bob.id}),
		"解除: ブロックしていない相手":    e.unblock(e.alice, e.bob.id),
		"解除: 自分自身":           e.unblock(e.alice, e.alice.id),
		"解除: 居ない利用者":         e.unblock(e.alice, newUUID(t)),
		"解除: 形式が正しくない":       e.unblock(e.alice, "not-a-uuid"),
		"解除: 識別名":            e.unblock(e.alice, e.bob.handle),
		"解除: U+0000":         e.unblock(e.alice, e.bob.id+"\x00"),
		"解除: 制御文字":           e.unblock(e.alice, "\n"),
		"解除: 空":              e.unblock(e.alice, ""),
		"解除: 値がない":           e.do("DELETE", "/api/blocks", e.alice, ""),
	})
	if got := e.log.String(); got != "" {
		t.Errorf("記録しない拒否を、記録に書いた:\n%s", got)
	}

	check(map[string]response{
		"ブロック: 相手が、ブロックしている(成立している)":  e.blockTo(e.alice, e.bob),
		"ブロック: 相手が、ブロックしている(成立していない)": e.blockTo(e.alice, e.carol),
	})
	// 会話の識別子の形で、alice も、bob をブロックする。その後も、相手を指定する形は、同じ応答である。
	wantOK(t, e.blockIn(e.alice, own), `{}`)
	check(map[string]response{"ブロック: 双方が、ブロックしている": e.blockTo(e.alice, e.bob)})
	log := e.log.String()
	const line = "msg=block_denied operation=block_partner source=127.0.0.1 actor="
	if strings.Count(log, "\n") != 3 || strings.Count(log, line+e.alice.id+"\n") != 3 {
		t.Errorf("記録が違う:\n%s", log)
	}
	if strings.Contains(log, e.bob.id) || strings.Contains(log, e.carol.id) {
		t.Errorf("記録に、相手を含めた:\n%s", log)
	}

	// CNV-06 による拒否。
	check(map[string]response{
		"ブロック: 存在しない会話":   e.blockIn(e.alice, newUUID(t)),
		"ブロック: 参加していない会話": e.blockIn(e.alice, others),
		"ブロック: 会話の形式の誤り":  e.blockIn(e.alice, "x"),
	})
	// 拒否した要求で、保管は、変わらない。
	e.wantBlocked(e.alice, blockedJSON(t, e.bob, false))
}

// BLK-02: ブロックの要求は、利用者ごとに、1時間に30回までである。解除と、一覧の取得には、上限がない。
func TestBlockLimit(t *testing.T) {
	e := newChatEnv(t)
	for range 29 {
		wantError(t, e.do("POST", "/api/blocks", e.alice, `{}`), http.StatusBadRequest, "invalid_input")
	}
	wantOK(t, e.blockTo(e.alice, e.bob), `{}`)
	wantError(t, e.blockTo(e.alice, e.carol), http.StatusTooManyRequests, "rate_limited")
	wantError(t, e.do("POST", "/api/blocks", e.alice, `{}`), http.StatusTooManyRequests, "rate_limited")
	wantOK(t, e.blockTo(e.bob, e.carol), `{}`)
	e.wantBlocked(e.alice, blockedJSON(t, e.bob, false))
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
}

// BLK-10、BLK-11: 50件の利用者には、残っていないことを、51件の利用者には、新しい側の50件と、続きを示す。続きの位置に、ほかの利用者の値を
// 指定しても、自分のブロックだけを示す。読み取れない値を、拒否する。
func TestBlockedPartnersPages(t *testing.T) {
	e := newEnv(t)
	alice := e.join("alice")
	base := time.Now().Add(-time.Hour)
	// want は、新しい順の、相手を識別する値。
	var want []string
	add := func(i int) user {
		partner := e.savePartner("相手 " + strconv.Itoa(i))
		e.saveBlock(alice, partner, base.Add(-time.Duration(i)*time.Second))
		want = append(want, partner.id)
		return partner
	}
	list := func(target string) (ids []string, next *string) {
		t.Helper()
		resp := e.do("GET", target, alice, "")
		if resp.status != http.StatusOK {
			t.Fatalf("一覧を、取得できない: %d %s", resp.status, resp.body)
		}
		var out struct {
			Partners []struct {
				ID string `json:"id"`
			} `json:"partners"`
			Next *string `json:"next"`
		}
		if err := json.Unmarshal([]byte(resp.body), &out); err != nil {
			t.Fatalf("応答を、読めない: %v: %s", err, resp.body)
		}
		for _, one := range out.Partners {
			ids = append(ids, one.ID)
		}
		return ids, out.Next
	}
	after := func(position string) string { return "/api/blocks?after=" + url.QueryEscape(position) }

	newest := add(0)
	for i := 1; i < 50; i++ {
		add(i)
	}
	// ほかの利用者のブロック。alice を、ブロックしているものと、alice の相手を、ブロックしているもの。
	e.saveBlock(newest, alice, base)
	e.saveBlock(newest, user{id: want[1]}, base)

	if got, next := list("/api/blocks"); !slices.Equal(got, want) || next != nil {
		t.Errorf("50件の利用者の一覧が違う: %d件 %v", len(got), next)
	}
	oldest := add(50)
	got, next := list("/api/blocks")
	if !slices.Equal(got, want[:50]) || next == nil {
		t.Fatalf("51件の利用者の一覧が違う: %d件 %v", len(got), next)
	}
	wantOK(t, e.do("GET", after(*next), alice, ""), `{"partners":[`+blockedJSON(t, oldest, false)+`],"next":null}`)

	// 作った値。ほかの利用者と、居ない利用者の値でも、同じである。
	for _, id := range []string{newest.id, alice.id, newUUID(t), "x"} {
		if got, _ := list(after("9999999999999999_" + id)); !slices.Equal(got, want[:50]) {
			t.Errorf("続きの位置に、%s を指定した一覧が違う: %d件", id, len(got))
		}
		wantOK(t, e.do("GET", after("0_"+id), alice, ""), `{"partners":[],"next":null}`)
	}
	for name, position := range map[string]string{
		"空": "", "区切りがない": "1", "数字でない": "1a_x", "17桁": strings.Repeat("1", 17) + "_x", "相手がない": "1_",
		"U+0000": "1_" + newest.id + "\x00", "制御文字": "1_\n",
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do("GET", after(position), alice, ""), http.StatusBadRequest, "invalid_input")
		})
	}
}

// find は、相手の識別名を指定して、会話を求める。
func (e *env) find(actor, partner user) response {
	e.t.Helper()
	return e.do("GET", "/api/conversations?partner="+url.QueryEscape(partner.handle), actor, "")
}

// relatedJSON は、ブロックの関係にある会話の、一覧の1件の、応答の形を返す。プレゼンスと、順を示す値は、示さない。
func relatedJSON(t *testing.T, partner user, last message, showsHandle, blocking bool) string {
	t.Helper()
	return `{"conversationId":"` + last.ConversationID + `","partner":` + blockedJSON(t, partner, showsHandle) +
		`,"partnerPresence":null,"lastSentAt":"` + last.SentAt + `","blocking":` + strconv.FormatBool(blocking) + `}`
}

// CNV-02、CNV-04、CMN-12: ブロックしている相手は、プロフィールと、ブロックしていることを示す。相手からブロックされている場合の応答は、
// 会話が成立していても、双方がブロックしていても、居ない相手と、状態コードと本体まで、同じである。こちらだけを、相手を含めずに記録する。
func TestFindConversationBlocked(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	wantOK(t, e.blockIn(e.alice, conv), `{}`)
	wantOK(t, e.blockTo(e.alice, e.carol), `{}`)
	e.log.reset()

	wantOK(t, e.find(e.alice, e.bob), `{"partner":`+e.bob.profile(t)+`,"conversationId":"`+conv+`","blocking":true}`)
	wantOK(t, e.find(e.alice, e.carol), `{"partner":`+e.carol.profile(t)+`,"conversationId":null,"blocking":true}`)
	absent := e.find(e.bob, user{handle: newHandle(t)})
	wantError(t, absent, http.StatusNotFound, "not_found")
	if got := e.log.String(); got != "" {
		t.Errorf("記録しないことを、記録に書いた:\n%s", got)
	}

	for name, actor := range map[string]user{"会話が成立している": e.bob, "会話が成立していない": e.carol} {
		if resp := e.find(actor, e.alice); resp != absent {
			t.Errorf("%s場合の応答が、居ない相手と違う: %d %s", name, resp.status, resp.body)
		}
	}
	wantOK(t, e.blockIn(e.bob, conv), `{}`)
	for name, resp := range map[string]response{"後にブロックした側": e.find(e.bob, e.alice), "先にブロックした側": e.find(e.alice, e.bob)} {
		if resp != absent {
			t.Errorf("双方の場合の、%sの応答が、居ない相手と違う: %d %s", name, resp.status, resp.body)
		}
	}
	e.wantDenied("find_conversation", e.bob, e.carol, e.bob, e.alice)

	// 双方が解除すると、元に戻る。
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	wantOK(t, e.unblock(e.bob, e.alice.id), `{}`)
	wantOK(t, e.find(e.bob, e.alice), `{"partner":`+e.alice.profile(t)+`,"conversationId":"`+conv+`","blocking":false}`)
}

// wantDenied は、記録が、ブロックの関係による拒否だけであり、要求を行った利用者が、actors であることを、順に依らずに確かめる。
// 行の全体を比べるため、相手を含めた行は、当たらない。
func (e *env) wantDenied(operation string, actors ...user) {
	e.t.Helper()
	var got, want []string
	for line := range strings.Lines(e.log.String()) {
		_, rest, _ := strings.Cut(strings.TrimSpace(line), "msg=")
		got = append(got, rest)
	}
	for _, actor := range actors {
		want = append(want, "block_denied operation="+operation+" source=127.0.0.1 actor="+actor.id)
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		e.t.Errorf("記録が違う:\n got  %q\n want %q", got, want)
	}
}

// CNV-08、CNV-13、PRES-04: ブロックの関係にある会話も、双方の一覧に残る。プレゼンスは、どちらの側にも、示さない。識別名は、相手から
// ブロックされている側に、示さない。1件分の応答は、一覧の1件と、同じ内容である。解除すると、元に戻る。
func TestConversationListBlocked(t *testing.T) {
	e := newChatEnv(t)
	last := e.mustSendTo(e.alice, e.bob, "ブロックの前")
	want := func(actor user, one string) {
		t.Helper()
		wantOK(t, e.do("GET", "/api/conversation-list", actor, ""), `{"conversations":[`+one+`],"next":null}`)
		wantOK(t, e.do("GET", "/api/conversation-list/"+last.ConversationID, actor, ""), one)
	}

	wantOK(t, e.blockIn(e.alice, last.ConversationID), `{}`)
	want(e.alice, relatedJSON(t, e.bob, last, true, true))
	want(e.bob, relatedJSON(t, e.alice, last, false, false))

	wantOK(t, e.blockIn(e.bob, last.ConversationID), `{}`)
	want(e.alice, relatedJSON(t, e.bob, last, false, true))
	want(e.bob, relatedJSON(t, e.alice, last, false, true))

	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	want(e.alice, relatedJSON(t, e.bob, last, false, false))
	want(e.bob, relatedJSON(t, e.alice, last, true, true))

	wantOK(t, e.unblock(e.bob, e.alice.id), `{}`)
	want(e.alice, listedJSON(t, e.bob, last))
	want(e.bob, listedJSON(t, e.alice, last))
}

// MSG-12、MSG-22、MSG-23、MSG-08、CMN-12: ブロックの関係にある間の送信を、2つの形で拒否する。ブロックの前に保管されたメッセージの、
// 送り直しも、拒否する。どれも、保管も、配信もしない。解除の後は、送信でき、拒否した送信は、自動では行われていない。
func TestSendMessageBlocked(t *testing.T) {
	e := newChatEnv(t)
	sendID := newUUID(t)
	first := e.sendTo(e.alice, e.bob, sendID, "ブロックの前")
	conv := mustMessage(t, first).ConversationID
	alice, bob := e.stream(e.alice), e.stream(e.bob)
	wantOK(t, e.blockIn(e.bob, conv), `{}`)
	e.log.reset()

	absent := e.sendTo(e.alice, user{handle: newHandle(t), id: newUUID(t)}, newUUID(t), "居ない相手")
	wantError(t, absent, http.StatusNotFound, "not_found")
	// alice は、bob からブロックされている。
	wantError(t, e.sendIn(e.alice, conv, newUUID(t), "会話の形"), http.StatusForbidden, "send_refused")
	wantError(t, e.sendIn(e.alice, conv, sendID, "ブロックの前"), http.StatusForbidden, "send_refused")
	for name, id := range map[string]string{"新しい送信": newUUID(t), "送り直し": sendID} {
		if resp := e.sendTo(e.alice, e.bob, id, "相手の形"); resp != absent {
			t.Errorf("%sの応答が、居ない相手と違う: %d %s", name, resp.status, resp.body)
		}
	}
	// bob は、alice をブロックしている。
	wantError(t, e.sendIn(e.bob, conv, newUUID(t), "会話の形"), http.StatusConflict, "blocking")
	wantError(t, e.sendTo(e.bob, e.alice, newUUID(t), "相手の形"), http.StatusConflict, "blocking")
	e.wantDenied("send_message", e.alice, e.alice, e.alice, e.alice, e.bob, e.bob)

	// 双方がブロックしている間は、相手の形は、見つからないことを、会話の形は、自分がブロックしていることを示す。
	wantOK(t, e.blockIn(e.alice, conv), `{}`)
	if resp := e.sendTo(e.alice, e.bob, newUUID(t), "双方"); resp != absent {
		t.Errorf("双方の場合の応答が、居ない相手と違う: %d %s", resp.status, resp.body)
	}
	wantError(t, e.sendIn(e.alice, conv, newUUID(t), "双方"), http.StatusConflict, "blocking")
	// alice だけが解除しても、bob のブロックは、残る。
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	wantError(t, e.sendIn(e.alice, conv, newUUID(t), "alice の解除の後"), http.StatusForbidden, "send_refused")

	// 双方が解除すると、送信でき、次に届くのは、その送信である。送り直しは、最初の完了を示す。
	wantOK(t, e.unblock(e.bob, e.alice.id), `{}`)
	if resp := e.sendIn(e.alice, conv, sendID, "ブロックの前"); resp != first {
		t.Errorf("解除の後の、送り直しの応答が違う: %d %s", resp.status, resp.body)
	}
	after := e.mustSendIn(e.alice, conv, "解除の後")
	for name, conn := range map[string]*websocket.Conn{"alice": alice, "bob": bob} {
		if got := receive(t, conn); got != after {
			t.Errorf("%s に、拒否した送信を、配信した: %+v", name, got)
		}
	}
	msgs, _ := e.history(e.bob, conv, "")
	wantPositions(t, msgs, 1, 2)
}

// MSG-12、MSG-22: 成立していない会話の相手への、最初の送信も、拒否し、会話を成立させない。
func TestFirstMessageBlocked(t *testing.T) {
	e := newChatEnv(t)
	wantOK(t, e.blockTo(e.alice, e.bob), `{}`)
	wantError(t, e.sendTo(e.alice, e.bob, newUUID(t), "ブロックしている相手へ"), http.StatusConflict, "blocking")
	wantError(t, e.sendTo(e.bob, e.alice, newUUID(t), "ブロックされている相手へ"), http.StatusNotFound, "not_found")
	if conv := e.findConversation(e.alice, e.bob.handle); conv != "" {
		t.Errorf("拒否した送信で、会話が成立した: %s", conv)
	}
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	e.mustSendTo(e.bob, e.alice, "解除の後")
}

// waitPresence は、配信の接続から、partner のプレゼンスの変化を、1件読み、online であることを確かめる。
// ほかの利用者の変化と、メッセージ(本人が送ったものを含む)は、読み飛ばす。
func waitPresence(t *testing.T, conn *websocket.Conn, partner user, online bool) {
	t.Helper()
	for {
		got := receiveAny(t, conn).Presence
		if got == nil || got.UserID != partner.id {
			continue
		}
		if got.Online != online {
			t.Fatalf("変化が違う: %+v", *got)
		}
		return
	}
}

// wantNoPresenceBefore は、次に届くメッセージが、want であり、その前に、users の変化が、届いていないことを確かめる。
func wantNoPresenceBefore(t *testing.T, conn *websocket.Conn, want message, users ...user) {
	t.Helper()
	got, before := receiveWithPresences(t, conn)
	if got.Message != want {
		t.Errorf("届いたメッセージが違う: %+v", got.Message)
	}
	for _, one := range before {
		if slices.ContainsFunc(users, func(u user) bool { return u.id == one.UserID }) {
			t.Errorf("変化が届いた: %+v", one)
		}
	}
}

// PRES-04、UC-26 事後条件: ブロックの関係にある間は、どちらの変化も、互いに届かず、ほかの相手には、届く。解除すると、取得が示し、次の変化から、
// 届く。carol は、3人の会話の相手であり、変化が定まったことを、carol に届いたことで確かめる。
func TestPresenceBlocked(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	toAlice := e.mustSendTo(e.carol, e.alice, "成立させる").ConversationID
	toBob := e.mustSendTo(e.carol, e.bob, "成立させる").ConversationID
	carol, alice := e.stream(e.carol), e.stream(e.alice)
	waitPresence(t, carol, e.alice, true)
	wantOK(t, e.blockIn(e.bob, conv), `{}`)

	// bob の変化は、ブロックされている alice に、届かない。
	e.stream(e.bob)
	waitPresence(t, carol, e.bob, true)
	wantOK(t, e.do("DELETE", "/api/session", e.bob, ""), `{}`)
	waitPresence(t, carol, e.bob, false)
	wantNoPresenceBefore(t, alice, e.mustSendIn(e.carol, toAlice, "alice へ"), e.bob)

	// alice の変化は、ブロックしている bob に、届かない。
	again := e.login(e.bob)
	bob := e.stream(again)
	waitPresence(t, carol, e.bob, true)
	wantOK(t, e.do("DELETE", "/api/session", e.alice, ""), `{}`)
	waitPresence(t, carol, e.alice, false)
	back := e.login(e.alice)
	alice = e.stream(back)
	waitPresence(t, carol, e.alice, true)
	wantNoPresenceBefore(t, bob, e.mustSendIn(e.carol, toBob, "bob へ"), e.alice)

	wantOK(t, e.unblock(again, e.alice.id), `{}`)
	if online, _ := e.partnerPresence(back, e.bob); !online {
		t.Errorf("解除の後の一覧が、オンラインの相手を、オフラインと示した")
	}
	wantOK(t, e.do("DELETE", "/api/session", again, ""), `{}`)
	waitPresence(t, alice, e.bob, false)
}

// BLK-09、PRES-04: ブロックと解除では、相手の接続にも、本人の、どの接続にも、何も届かない。次に届くのは、解除の後のメッセージである。
func TestBlockDeliversNothing(t *testing.T) {
	e := newChatEnv(t)
	conv := e.mustSendTo(e.alice, e.bob, "成立させる").ConversationID
	e.mustSendTo(e.carol, e.alice, "成立させる")
	e.mustSendTo(e.carol, e.bob, "成立させる")
	// 接続が成り立った時の変化を、先に、読み終える。bob の変化の宛先は、carol に届いた時点で、定まっており、後から開く alice の接続を、
	// 含まない。
	carol, bob := e.stream(e.carol), e.stream(e.bob)
	waitPresence(t, carol, e.bob, true)
	alice1 := e.stream(e.alice)
	waitPresence(t, bob, e.alice, true)
	alice2 := e.stream(e.alice)

	wantOK(t, e.blockIn(e.alice, conv), `{}`)
	wantOK(t, e.blockIn(e.bob, conv), `{}`)
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)
	wantOK(t, e.unblock(e.bob, e.alice.id), `{}`)
	wantOK(t, e.blockTo(e.alice, e.bob), `{}`)
	wantOK(t, e.unblock(e.alice, e.bob.id), `{}`)

	sent := e.mustSendIn(e.bob, conv, "解除の後")
	for _, conn := range []*websocket.Conn{alice1, alice2, bob} {
		wantNoPresenceBefore(t, conn, sent, e.alice, e.bob)
	}
}
