package httpapi

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// failBlockPorts は、ブロックに関わる口の、どれにも、err を返させる。
func (f *fixture) failBlockPorts(err error) {
	f.block.err, f.unblock.err, f.blocked.err = err, err, err
}

// blockRequests は、ブロックに関わる要求の、それぞれ。どの項目にも、value を入れる。
func blockRequests(value string) []*http.Request {
	return []*http.Request{
		as(request("POST", "/api/blocks", `{"conversationId":"`+value+`","partner":"`+value+`","partnerId":"`+value+`"}`), value),
		as(request("DELETE", "/api/blocks?partnerId="+value, ""), value),
		as(request("GET", "/api/blocks?after="+value, ""), value),
	}
}

// BLK-01: 値が null の項目と、ない項目は、指定がないこととして渡す。形の誤り(BLK-03)を、判定しない。
func TestBlockPartner(t *testing.T) {
	for name, tt := range map[string]struct {
		body                               string
		conversationID, partner, partnerID *string
	}{
		"会話の識別子":   {`{"conversationId":"x"}`, ptr("x"), nil, nil},
		"相手":       {`{"partner":"bob","partnerId":"id-bob"}`, nil, ptr("bob"), ptr("id-bob")},
		"null と、空": {`{"conversationId":null,"partner":"","partnerId":null}`, nil, ptr(""), nil},
		"すべて":      {`{"conversationId":"x","partner":"y","partnerId":"z","extra":1}`, ptr("x"), ptr("y"), ptr("z")},
		"何もない":     {`{}`, nil, nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantJSON(t, f.do(as(request("POST", "/api/blocks", tt.body), "alice")), http.StatusOK, `{}`)
			if f.block.in.Caller != callerOf("alice") {
				t.Errorf("要求に伴うものが違う: %+v", f.block.in.Caller)
			}
			wantPtr(t, "conversationId", f.block.in.ConversationID, tt.conversationID)
			wantPtr(t, "partner", f.block.in.Partner, tt.partner)
			wantPtr(t, "partnerId", f.block.in.PartnerID, tt.partnerID)
			if f.portCalls() != 1 {
				t.Errorf("呼んだ口の回数が違う: %d", f.portCalls())
			}
		})
	}
}

// CMN-10: 読み取れない本体を、拒否する。
func TestUnreadableBlockBody(t *testing.T) {
	for _, body := range []string{"", `{`, `[]`, `{"partner":1}`, "{\"partner\":\"\xff\"}", `{"partnerId":"\ud800"}`, `{"partner":"a","partner":"b"}`} {
		f := newFixture(t)
		wantError(t, f.do(as(request("POST", "/api/blocks", body), "alice")), http.StatusBadRequest, "unreadable")
		if f.portCalls() != 0 {
			t.Errorf("%q: 口を呼んだ", body)
		}
	}
}

// BLK-06、BLK-07: 相手を識別する値を、形式を確かめずに、口へ渡す。値がない要求も、空として、渡す。
func TestUnblockPartner(t *testing.T) {
	for target, want := range map[string]string{
		"/api/blocks?partnerId=id-bob":   "id-bob",
		"/api/blocks?partnerId=x%20%00y": "x \x00y",
		"/api/blocks?partnerId=":         "",
		"/api/blocks":                    "",
	} {
		f := newFixture(t)
		wantJSON(t, f.do(as(request("DELETE", target, ""), "alice")), http.StatusOK, `{}`)
		if f.unblock.in != (inport.UnblockPartnerInput{Caller: callerOf("alice"), PartnerID: want}) || f.portCalls() != 1 {
			t.Errorf("%s: 入力が違う: %+v", target, f.unblock.in)
		}
	}
	// CMN-10: 問い合わせの引数の形が、崩れている。
	f := newFixture(t)
	wantError(t, f.do(as(request("DELETE", "/api/blocks?partnerId=%zz", ""), "alice")), http.StatusBadRequest, "unreadable")
	if f.portCalls() != 0 {
		t.Errorf("口を呼んだ")
	}
}

// BLK-10: 示さない識別名は、null で表す。ブロックした時点を、含めない。続きの位置は、形式を確かめずに、口へ渡す。
func TestListBlockedPartners(t *testing.T) {
	f := newFixture(t)
	f.blocked.out = inport.ListBlockedPartnersOutput{
		Partners: []inport.PartnerOutput{
			{ID: "id-bob", Handle: ptr("bob"), DisplayName: "<b>ボブ"},
			{ID: "id-carol", DisplayName: "キャロル"},
		},
		Next: ptr("続きの位置"),
	}
	rec := f.do(as(request("GET", "/api/blocks?after=x%20y", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"partners":[{"id":"id-bob","handle":"bob","displayName":"<b>ボブ"},{"id":"id-carol","handle":null,"displayName":"キャロル"}],"next":"続きの位置"}`)
	if f.blocked.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.blocked.in.Caller)
	}
	wantPtr(t, "after", f.blocked.in.After, ptr("x y"))

	// 位置の指定がない。相手が居ない場合も、並びは、空の配列で、続きが残っていないことは、null で表す。
	f.blocked.out = inport.ListBlockedPartnersOutput{}
	wantJSON(t, f.do(as(request("GET", "/api/blocks", ""), "alice")), http.StatusOK, `{"partners":[],"next":null}`)
	wantPtr(t, "after", f.blocked.in.After, nil)
	f.do(as(request("GET", "/api/blocks?after=", ""), "alice"))
	wantPtr(t, "after", f.blocked.in.After, ptr(""))
}

// BLK-02〜05、BLK-07、BLK-11、CMN-02、CMN-07: 拒否と、処理の失敗の応答は、符号だけであり、記録に、もう1度、書かない。
func TestBlockErrors(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{inport.Rejection{Reason: inport.ReasonLoginRequired}, 401, "login_required"},
		{inport.Rejection{Reason: inport.ReasonRateLimited}, 429, "rate_limited"},
		{inport.Rejection{Reason: inport.ReasonInvalidInput}, 400, "invalid_input"},
		{inport.Rejection{Reason: inport.ReasonPartnerIsSelf}, 422, "partner_is_self"},
		{inport.Rejection{Reason: inport.ReasonNotFound}, 404, "not_found"},
		{errInjected, 500, "internal"},
	} {
		f := newFixture(t)
		f.failBlockPorts(fmt.Errorf("包んだ: %w", c.err))
		for _, r := range blockRequests("bob") {
			wantError(t, f.do(r), c.status, c.code)
		}
		if got := f.log.String(); got != "" {
			t.Errorf("%s: 記録に書いた: %s", c.code, got)
		}
	}

	// CMN-04: 定めていない理由の拒否の記録に、取り出した値を、書かない。
	const secret = "secretvalue"
	f := newFixture(t)
	f.failBlockPorts(inport.Rejection{Reason: 999})
	for _, r := range blockRequests(secret) {
		wantError(t, f.do(r), http.StatusInternalServerError, "internal")
	}
	if log := f.log.String(); strings.Count(log, "\n") != 3 || strings.Contains(log, secret) {
		t.Errorf("記録が違う:\n%s", log)
	}
}
