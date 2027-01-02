package httpapi

import (
	"net/http"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// CNV-08、PRES-04: 会話の一覧。示さない識別名と、プレゼンスは、null で表す。続きの位置は、問い合わせの引数から取り出し、形式を確かめずに、口へ渡す。
func TestListConversations(t *testing.T) {
	const otherID = "22222222-2222-4222-8222-222222222222"
	f := newFixture(t)
	f.list.out = inport.ListConversationsOutput{
		Conversations: []inport.ListedConversationOutput{
			{
				ConversationID: convID,
				Partner:        inport.PartnerOutput{ID: "id-bob", Handle: ptr("bob"), DisplayName: "<b>ボブ"},
				// 順を示す値は、数として渡す。
				PartnerPresence: &inport.PresenceOutput{Online: true, Revision: 9007199254740991},
				// 協定世界時でない基準の時刻。ミリ秒の末尾が、0 である。
				LastSentAt: time.Date(2026, 12, 27, 21, 30, 45, 120000000, time.FixedZone("JST", 9*60*60)),
			},
			{
				// 識別名と、プレゼンスを、示さない相手。
				ConversationID: otherID,
				Partner:        inport.PartnerOutput{ID: "id-carol", DisplayName: "キャロル"},
				LastSentAt:     time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC),
				Blocking:       true,
			},
		},
		Next: ptr("続きの位置"),
	}
	rec := f.do(as(request("GET", "/api/conversation-list?after=x%20y", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"conversations":[`+
		`{"conversationId":"`+convID+`","partner":{"id":"id-bob","handle":"bob","displayName":"<b>ボブ"},"partnerPresence":{"online":true,"revision":9007199254740991},"lastSentAt":"2026-12-27T12:30:45.120Z","blocking":false},`+
		`{"conversationId":"`+otherID+`","partner":{"id":"id-carol","handle":null,"displayName":"キャロル"},"partnerPresence":null,"lastSentAt":"2026-12-27T12:00:00.000Z","blocking":true}`+
		`],"next":"続きの位置"}`)
	if f.list.in.Caller != callerOf("alice") {
		t.Errorf("要求に伴うものが違う: %+v", f.list.in.Caller)
	}
	wantPtr(t, "after", f.list.in.After, ptr("x y"))

	// 位置の指定がない。会話がない場合も、並びは、空の配列で、続きが残っていないことは、null で表す。
	f.list.out = inport.ListConversationsOutput{}
	rec = f.do(as(request("GET", "/api/conversation-list", ""), "alice"))
	wantJSON(t, rec, http.StatusOK, `{"conversations":[],"next":null}`)
	wantPtr(t, "after", f.list.in.After, nil)

	// 長さが 0 の位置は、指定があるものとして渡す。
	f.do(as(request("GET", "/api/conversation-list?after=", ""), "alice"))
	wantPtr(t, "after", f.list.in.After, ptr(""))
	if f.portCalls() != 3 || f.list.calls != 3 {
		t.Errorf("呼んだ口が違う: 一覧 %d回、合計 %d回", f.list.calls, f.portCalls())
	}
}

// CNV-13、PRES-04: 一覧の1件分。会話の識別子は、経路から取り出し、形式を確かめずに、口へ渡す。
func TestReadListedConversation(t *testing.T) {
	f := newFixture(t)
	f.listed.out = inport.ListedConversationOutput{
		ConversationID:  convID,
		Partner:         inport.PartnerOutput{ID: "id-bob", Handle: ptr("bob"), DisplayName: "ボブ"},
		PartnerPresence: &inport.PresenceOutput{Online: true, Revision: 12},
		LastSentAt:      time.Date(2026, 12, 27, 12, 0, 0, 5000000, time.UTC),
	}
	rec := f.do(as(request("GET", "/api/conversation-list/"+convID, ""), "alice"))
	wantJSON(t, rec, http.StatusOK,
		`{"conversationId":"`+convID+`","partner":{"id":"id-bob","handle":"bob","displayName":"ボブ"},"partnerPresence":{"online":true,"revision":12},"lastSentAt":"2026-12-27T12:00:00.005Z","blocking":false}`)
	if f.listed.in != (inport.ReadListedConversationInput{Caller: callerOf("alice"), ConversationID: convID}) {
		t.Errorf("入力が違う: %+v", f.listed.in)
	}

	f.do(as(request("GET", "/api/conversation-list/not-a-uuid", ""), "alice"))
	if f.listed.in.ConversationID != "not-a-uuid" {
		t.Errorf("形式を確かめずに、渡していない: %q", f.listed.in.ConversationID)
	}
	if f.portCalls() != 2 || f.listed.calls != 2 {
		t.Errorf("呼んだ口が違う: 1件分 %d回、合計 %d回", f.listed.calls, f.portCalls())
	}
}
