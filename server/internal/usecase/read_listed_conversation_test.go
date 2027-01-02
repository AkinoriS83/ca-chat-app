package usecase

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) readListed(caller inport.Caller, conversationID string) (inport.ListedConversationOutput, error) {
	return NewReadListedConversation(f.sessions, f.accounts, f.store, f.blocks, f.delivery, f.log, f.clock).
		Execute(context.Background(), inport.ReadListedConversationInput{Caller: caller, ConversationID: conversationID})
}

// CNV-13、PRES-04: 参加者の、どちらにも、もう一方のプロフィールと、プレゼンス、最後の送信の日時を返す。
func TestReadListedConversation(t *testing.T) {
	for user, want := range map[domain.UserID]inport.ListedConversationOutput{
		alice: {
			Partner:         inport.PartnerOutput{ID: string(bob), Handle: ptr("bob"), DisplayName: "表示名 bob"},
			PartnerPresence: &inport.PresenceOutput{Online: true, Revision: 4},
		},
		bob: {
			Partner:         inport.PartnerOutput{ID: string(alice), Handle: ptr("alice"), DisplayName: "表示名 alice"},
			PartnerPresence: &inport.PresenceOutput{Online: false, Revision: 3},
		},
	} {
		t.Run(string(user), func(t *testing.T) {
			f := newFixture(t)
			f.store.lastSentAt = listedNewer
			f.delivery.counts = map[domain.UserID]fakeCount{alice: {0, 3}, bob: {1, 4}}
			out, err := f.readListed(as(user), convAliceBob)
			if err != nil {
				t.Fatal(err)
			}
			want.ConversationID, want.LastSentAt = convAliceBob, listedNewer
			if !reflect.DeepEqual(out, want) {
				t.Errorf("got %+v, want %+v", out, want)
			}
			wantEvents(t, f.events, "FindSession", "Find", "LastSentAt", "FindByIDs", "Directions", "CountOf")
			if f.store.lastSentAtID.String() != convAliceBob {
				t.Errorf("引いた会話が違う: %s", f.store.lastSentAtID)
			}
			wantRecorded(t, f.log)
		})
	}
}

// CNV-13、PRES-04: ブロックの関係にある会話も、拒否せずに、一覧の1件と同じ内容を返す。ブロックしている側には、識別名と、ブロックして
// いることを、されている側には、表示名だけを示す。どちらにも、プレゼンスを示さない。
func TestReadListedConversationBlocked(t *testing.T) {
	for user, want := range map[domain.UserID]inport.ListedConversationOutput{
		alice: {Partner: inport.PartnerOutput{ID: string(bob), Handle: ptr("bob"), DisplayName: "表示名 bob"}, Blocking: true},
		bob:   {Partner: inport.PartnerOutput{ID: string(alice), DisplayName: "表示名 alice"}},
	} {
		t.Run(string(user), func(t *testing.T) {
			f := newFixture(t)
			f.store.lastSentAt = listedNewer
			f.blocked(alice, bob)
			out, err := f.readListed(as(user), convAliceBob)
			if err != nil {
				t.Fatal(err)
			}
			want.ConversationID, want.LastSentAt = convAliceBob, listedNewer
			if !reflect.DeepEqual(out, want) {
				t.Errorf("got %+v, want %+v", out, want)
			}
			wantEvents(t, f.events, "FindSession", "Find", "LastSentAt", "FindByIDs", "Directions")
			wantRecorded(t, f.log)
		})
	}
}

// CNV-14、CNV-06: どの場合も、同じ理由で拒否し、記録する(CMN-12)。最後の送信の日時、相手、プレゼンスは、引かない。
func TestReadListedConversationRejections(t *testing.T) {
	for name, tt := range map[string]struct {
		id     string
		events []string
	}{
		"存在しない会話":   {convUnknown, []string{"FindSession", "Find"}},
		"参加していない会話": {convBobCarol, []string{"FindSession", "Find"}},
		"形式が正しくない":  {"1", []string{"FindSession"}},
		"空":         {"", []string{"FindSession"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.store.lastSentAt = listedNewer
			_, err := f.readListed(as(alice), tt.id)
			wantRejection(t, err, inport.ReasonNotFound)
			wantEvents(t, f.events, tt.events...)
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventConversationDenied, Operation: "read_listed_conversation", Source: testSource, Actor: alice})
		})
	}
}

// CMN-07: 保管先の失敗、メッセージのない会話、居ない相手は、拒否ではなく、処理の失敗として返す。
func TestReadListedConversationFailure(t *testing.T) {
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		cause  error
	}{
		"会話を引けない":       {func(f *fixture) { f.store.findErr = errInjected }, errInjected},
		"最後の送信の日時を引けない": {func(f *fixture) { f.store.lastSentAtErr = errInjected }, errInjected},
		"最後の送信の日時がない":   {func(f *fixture) { f.store.lastSentAt = time.Time{} }, errConversationEmpty},
		"相手を引けない":       {func(f *fixture) { f.accounts.errs["FindByIDs"] = errInjected }, errInjected},
		"向きを引けない":       {func(f *fixture) { f.blocks.errs["Directions"] = errInjected }, errInjected},
		"相手が居ない":        {func(f *fixture) { f.accounts.users = nil }, errPartnerMissing},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.store.lastSentAt = listedNewer
			tt.inject(f)
			_, err := f.readListed(as(alice), convAliceBob)
			wantFailureOf(t, err, tt.cause)
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "read_listed_conversation", Source: testSource, Actor: alice, Err: tt.cause})
		})
	}
}
