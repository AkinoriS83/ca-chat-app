package usecase

import (
	"context"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) find(caller inport.Caller, partner string) (inport.FindConversationOutput, error) {
	return NewFindConversation(f.sessions, f.accounts, f.store, f.blocks, f.limiter, f.log, f.clock).
		Execute(context.Background(), inport.FindConversationInput{Caller: caller, Partner: partner})
}

// CNV-02: 相手のプロフィールと、成立している会話の識別子を返す。成立していないことは、拒否ではない。
func TestFindConversation(t *testing.T) {
	f := newFixture(t)
	out, err := f.find(as(bob), "alice")
	if err != nil {
		t.Fatal(err)
	}
	want := inport.FindConversationOutput{
		Partner:     inport.ProfileOutput{ID: string(alice), Handle: "alice", DisplayName: "表示名 alice"},
		Established: true, ConversationID: convAliceBob,
	}
	if out != want {
		t.Errorf("got %+v, want %+v", out, want)
	}
	wantEvents(t, f.events, "FindSession", "FindByHandle", "Directions", "FindByPair")

	out, err = f.find(as(alice), "carol")
	if err != nil {
		t.Fatal(err)
	}
	want = inport.FindConversationOutput{Partner: inport.ProfileOutput{ID: string(carol), Handle: "carol", DisplayName: "表示名 carol"}}
	if out != want {
		t.Errorf("got %+v, want %+v", out, want)
	}
	wantRecorded(t, f.log)
}

// CNV-03、CNV-04。
func TestFindConversationRejections(t *testing.T) {
	for name, tt := range map[string]struct {
		partner string
		reason  inport.Reason
	}{
		"CNV-03 自分自身":      {"alice", inport.ReasonPartnerIsSelf},
		"CNV-04 居ない識別名":    {"dave", inport.ReasonNotFound},
		"CNV-04 指定がない":     {"", inport.ReasonNotFound},
		"CNV-04 形式が正しくない":  {"Bob", inport.ReasonNotFound},
		"CNV-04 識別名の一部":    {"car", inport.ReasonNotFound},
		"CNV-04 利用者を識別する値": {string(bob), inport.ReasonNotFound},
		"CNV-04 自分を識別する値":  {string(alice), inport.ReasonNotFound},
		"CNV-04 相手の連絡先":    {"bob@example.com", inport.ReasonNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.find(as(alice), tt.partner)
			if err != error(inport.Rejection{Reason: tt.reason}) {
				t.Errorf("拒否が違う: %#v", err)
			}
			wantRecorded(t, f.log)
		})
	}
}

// CNV-02、CNV-04、CMN-12: 要求を行った利用者がブロックしている相手は、プロフィールとともに、ブロックしていることを示す。相手が、
// 要求を行った利用者をブロックしている場合は、会話が成立していても、双方がブロックしていても、居ない相手と同じ拒否とし、記録する。
func TestFindConversationBlocked(t *testing.T) {
	for name, partner := range map[string]domain.UserID{"会話が成立している": bob, "会話が成立していない": carol} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.blocked(alice, partner)
			out, err := f.find(as(alice), handleOf(partner))
			if err != nil {
				t.Fatal(err)
			}
			if !out.Blocking || out.Partner.ID != string(partner) || out.Partner.Handle != handleOf(partner) || out.Established != (partner == bob) {
				t.Errorf("ブロックしている相手の結果が違う: %+v", out)
			}
			wantRecorded(t, f.log)

			for _, mutual := range []bool{false, true} {
				f := newFixture(t)
				f.blocked(partner, alice)
				if mutual {
					f.blocked(alice, partner)
				}
				out, err := f.find(as(alice), handleOf(partner))
				if err != error(inport.Rejection{Reason: inport.ReasonNotFound}) || out != (inport.FindConversationOutput{}) {
					t.Fatalf("拒否が違う(双方 %v): %+v %#v", mutual, out, err)
				}
				wantEvents(t, f.events, "FindSession", "FindByHandle", "Directions")
				wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventBlockDenied, Operation: "find_conversation", Source: testSource, Actor: alice})
			}
		})
	}
}

// CNV-07: 利用者ごとに、1時間に30回まで。後の判定で拒否した要求も、数える。CNV-03、CNV-04 より先に判定する。
func TestFindConversationLimit(t *testing.T) {
	f := newFixture(t)
	for user := range f.sessions.sessions {
		session := f.sessions.sessions[user]
		session.ExpiresAt = f.now.Add(24 * time.Hour)
		f.sessions.sessions[user] = session
	}
	first := f.now
	for i := range 30 {
		if _, err := f.find(as(alice), "alice"); err != error(inport.Rejection{Reason: inport.ReasonPartnerIsSelf}) {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	_, err := f.find(as(alice), "alice")
	wantRejection(t, err, inport.ReasonRateLimited)
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "find_conversation", Source: testSource, Actor: alice})
	if _, err := f.find(as(bob), "alice"); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if _, err := f.find(as(alice), "bob"); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-07: 保管先の失敗は、拒否ではなく、処理の失敗として返す。
func TestFindConversationFailure(t *testing.T) {
	for name, inject := range map[string]func(f *fixture){
		"相手を引けない": func(f *fixture) { f.accounts.errs["FindByHandle"] = errInjected },
		"向きを引けない": func(f *fixture) { f.blocks.errs["Directions"] = errInjected },
		"会話を引けない": func(f *fixture) { f.store.findErr = errInjected },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			inject(f)
			_, err := f.find(as(alice), "bob")
			wantFailure(t, err)
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "find_conversation", Source: testSource, Actor: alice})
		})
	}
}
