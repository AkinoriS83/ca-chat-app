package usecase

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) listConversations(caller inport.Caller, after *string) (inport.ListConversationsOutput, error) {
	return NewListConversations(f.sessions, f.accounts, f.store, f.blocks, f.delivery, f.log, f.clock).
		Execute(context.Background(), inport.ListConversationsInput{Caller: caller, After: after})
}

// 一覧の、最後の送信の日時。マイクロ秒の端数を持つ。
var (
	listedNewer = time.Date(2026, 12, 31, 12, 34, 56, 123456000, time.UTC)
	listedOlder = listedNewer.Add(-time.Hour)
)

// listBob は、bob の2つの会話を、一覧として返すようにする。bob は、組の中で、後の側と、先の側である。
func (f *fixture) listBob() {
	f.store.listed = []domain.ListedConversation{
		{Conversation: f.store.convs[1], LastSentAt: listedNewer},
		{Conversation: f.store.convs[0], LastSentAt: listedOlder},
	}
}

// CNV-08: 先頭から、50件までを求め、保管先が返した並びの通りに、相手の、その時点のプロフィールと、
// プレゼンス(PRES-04)を添えて返す。相手と、ブロックの向きは、会話の数に依らず、1回で引く。プレゼンスは、相手の、数える接続の数から決め、引いた時の、順を示す値を添える。
func TestListConversations(t *testing.T) {
	f := newFixture(t)
	f.listBob()
	name := domain.RestoreDisplayName("改めた表示名")
	f.accounts.find(alice).user.DisplayName = name
	// 要求を行った利用者(bob)の値は、どこにも現れない。
	f.delivery.counts = map[domain.UserID]fakeCount{carol: {2, 7}, alice: {0, 8}, bob: {1, 9}}

	out, err := f.listConversations(as(bob), nil)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "ListByParticipant", "FindByIDs", "Directions", "CountOf", "CountOf")
	if f.store.listedUser != bob || f.store.listedAfter != nil || f.store.listedLimit != 50 {
		t.Fatalf("一覧の求め方が違う: user=%s after=%v limit=%d", f.store.listedUser, f.store.listedAfter, f.store.listedLimit)
	}
	want := []inport.ListedConversationOutput{
		{ConversationID: convBobCarol, Partner: inport.PartnerOutput{ID: string(carol), Handle: ptr("carol"), DisplayName: "表示名 carol"}, PartnerPresence: &inport.PresenceOutput{Online: true, Revision: 7}, LastSentAt: listedNewer},
		{ConversationID: convAliceBob, Partner: inport.PartnerOutput{ID: string(alice), Handle: ptr("alice"), DisplayName: name.String()}, PartnerPresence: &inport.PresenceOutput{Online: false, Revision: 8}, LastSentAt: listedOlder},
	}
	if !reflect.DeepEqual(out.Conversations, want) {
		t.Errorf("got %+v, want %+v", out.Conversations, want)
	}
	if out.Next != nil {
		t.Errorf("続きがないのに、位置を返した: %q", *out.Next)
	}
	wantRecorded(t, f.log)
}

// CNV-08、PRES-04、BLK-08: ブロックの向きごとの、一覧の1件。識別名は、相手が、要求を行った利用者をブロックしている場合に、
// プレゼンスは、ブロックの関係にある場合に、示さない。示さない相手の、登録の数は、引かない。ほかの会話には、及ばない。
func TestListConversationsBlocked(t *testing.T) {
	for name, tt := range map[string]struct {
		blocking, blockedBy bool
		handle              *string
	}{
		"相手を、ブロックしている": {true, false, ptr("carol")},
		"相手が、ブロックしている": {false, true, nil},
		"双方が、ブロックしている": {true, true, nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.listBob()
			f.delivery.counts = map[domain.UserID]fakeCount{carol: {2, 7}, alice: {1, 8}}
			if tt.blocking {
				f.blocked(bob, carol)
			}
			if tt.blockedBy {
				f.blocked(carol, bob)
			}
			// 相手どうしのブロックは、要求を行った利用者に、関わらない。
			f.blocked(alice, carol)

			out, err := f.listConversations(as(bob), nil)
			if err != nil {
				t.Fatal(err)
			}
			wantEvents(t, f.events, "FindSession", "ListByParticipant", "FindByIDs", "Directions", "CountOf")
			want := []inport.ListedConversationOutput{
				{ConversationID: convBobCarol, Partner: inport.PartnerOutput{ID: string(carol), Handle: tt.handle, DisplayName: "表示名 carol"}, LastSentAt: listedNewer, Blocking: tt.blocking},
				{ConversationID: convAliceBob, Partner: inport.PartnerOutput{ID: string(alice), Handle: ptr("alice"), DisplayName: "表示名 alice"}, PartnerPresence: &inport.PresenceOutput{Online: true, Revision: 8}, LastSentAt: listedOlder},
			}
			if !reflect.DeepEqual(out.Conversations, want) {
				t.Errorf("got %+v, want %+v", out.Conversations, want)
			}
			wantRecorded(t, f.log)
		})
	}
}

// CNV-08: 続きが残っている場合は、返した最後の会話の位置を返す。その値を指定すると、その位置より後ろを求める。
func TestListConversationsNext(t *testing.T) {
	f := newFixture(t)
	f.listBob()
	f.store.listedMore = true
	out, err := f.listConversations(as(bob), nil)
	if err != nil {
		t.Fatal(err)
	}
	last := f.store.listed[1].Position()
	if out.Next == nil || *out.Next != last.String() {
		t.Fatalf("続きの位置が違う: got %v, want %q", out.Next, last)
	}

	f.store.listed, f.store.listedMore = nil, false
	out, err = f.listConversations(as(bob), out.Next)
	if err != nil {
		t.Fatal(err)
	}
	if f.store.listedAfter == nil || *f.store.listedAfter != last || f.store.listedLimit != 50 {
		t.Fatalf("続きの求め方が違う: after=%v limit=%d", f.store.listedAfter, f.store.listedLimit)
	}
	// 会話がない場合も、空の並びを返す。
	if out.Next != nil || out.Conversations == nil || len(out.Conversations) != 0 {
		t.Fatalf("got %+v", out)
	}
}

// CNV-11: 続きの位置として、読み取れない値は、保管先に渡さずに、拒否する。記録しない(CMN-12)。
func TestListConversationsInvalidPosition(t *testing.T) {
	for name, after := range map[string]string{
		"空":            "",
		"区切りがない":       "1",
		"数字でない":        "x_" + convAliceBob,
		"17桁":          "10000000000000000_" + convAliceBob,
		"識別子の形式が正しくない": "1_x",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.listConversations(as(alice), &after)
			wantRejection(t, err, inport.ReasonInvalidInput)
			wantEvents(t, f.events, "FindSession")
			wantRecorded(t, f.log)
		})
	}
}

// CMN-07: 保管先の失敗と、居ない相手は、拒否ではなく、処理の失敗として返す。
func TestListConversationsFailure(t *testing.T) {
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		cause  error
	}{
		"一覧を引けない": {func(f *fixture) { f.store.listedErr = errInjected }, errInjected},
		"相手を引けない": {func(f *fixture) { f.accounts.errs["FindByIDs"] = errInjected }, errInjected},
		"向きを引けない": {func(f *fixture) { f.blocks.errs["Directions"] = errInjected }, errInjected},
		"相手が居ない":  {func(f *fixture) { f.accounts.users = nil }, errPartnerMissing},
		"一部の相手が居ない": {func(f *fixture) {
			f.accounts.users = slices.DeleteFunc(f.accounts.users, func(a account) bool { return a.user.ID == alice })
		}, errPartnerMissing},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.listBob()
			tt.inject(f)
			out, err := f.listConversations(as(bob), nil)
			wantFailureOf(t, err, tt.cause)
			if out.Conversations != nil || out.Next != nil {
				t.Errorf("失敗で、内容を返した: %+v", out)
			}
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "list_conversations", Source: testSource, Actor: bob, Err: tt.cause})
		})
	}
}
