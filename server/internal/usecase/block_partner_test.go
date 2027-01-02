package usecase

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) block(caller inport.Caller, conversationID, partner, partnerID *string) error {
	return NewBlockPartner(f.sessions, f.accounts, f.store, f.blocks, f.limiter, f.log, f.clock).
		Execute(context.Background(), inport.BlockPartnerInput{Caller: caller, ConversationID: conversationID, Partner: partner, PartnerID: partnerID})
}

// blockUser は、相手を指定する形で、ブロックを求める。
func (f *fixture) blockUser(caller inport.Caller, partner domain.UserID) error {
	return f.block(caller, nil, ptr(handleOf(partner)), ptr(string(partner)))
}

// blocked は、保管に、ブロックを、直接加える。
func (f *fixture) blocked(blocker, blocked domain.UserID) {
	f.blocks.blocks = append(f.blocks.blocks, fakeBlock{blocker, blocked, f.now})
}

// extendSessions は、どの利用者のログイン状態も、1日の間、有効にする。
func (f *fixture) extendSessions() {
	for token, session := range f.sessions.sessions {
		session.ExpiresAt = f.now.Add(24 * time.Hour)
		f.sessions.sessions[token] = session
	}
}

// BLK-01: 2つの形で、ブロックを、操作の時刻とともに保管する。記録しない。会話の識別子の形では、もう一方の参加者を相手とし、
// 向きを引かない。
func TestBlockPartner(t *testing.T) {
	for name, tt := range map[string]struct {
		actor, partner domain.UserID
		run            func(f *fixture) error
		events         []string
	}{
		"会話の識別子": {bob, alice, func(f *fixture) error { return f.block(as(bob), ptr(convAliceBob), nil, nil) },
			[]string{"FindSession", "Find", "Block"}},
		"成立していない会話の相手": {alice, carol, func(f *fixture) error { return f.blockUser(as(alice), carol) },
			[]string{"FindSession", "FindByHandle", "Directions", "Block"}},
		"成立している会話の相手": {alice, bob, func(f *fixture) error { return f.blockUser(as(alice), bob) },
			[]string{"FindSession", "FindByHandle", "Directions", "Block"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			if err := tt.run(f); err != nil {
				t.Fatal(err)
			}
			wantEvents(t, f.events, tt.events...)
			if want := []fakeBlock{{tt.actor, tt.partner, f.now}}; !slices.Equal(f.blocks.blocks, want) {
				t.Errorf("保管が違う: got %+v, want %+v", f.blocks.blocks, want)
			}
			wantRecorded(t, f.log)

			// 既にブロックしている相手へのブロックは、何も変えず、完了する。
			first := slices.Clone(f.blocks.blocks)
			f.now = f.now.Add(time.Minute)
			if err := tt.run(f); err != nil {
				t.Fatalf("2度目のブロックを、拒否した: %v", err)
			}
			if !slices.Equal(f.blocks.blocks, first) {
				t.Errorf("2度目のブロックで、保管が変わった: %+v", f.blocks.blocks)
			}
			wantRecorded(t, f.log)
		})
	}
}

// BLK-01、BLK-05、CMN-12: 相手が、要求を行った利用者をブロックしている場合、会話の識別子の形は、受け付ける。相手を指定する形は、
// 会話が成立していても、要求を行った利用者も、既にブロックしていても、居ない相手と同じ拒否とし、こちらだけを記録する。
func TestBlockPartnerBlockedBy(t *testing.T) {
	for name, partner := range map[string]domain.UserID{"会話が成立している": bob, "会話が成立していない": carol} {
		for _, mutual := range []bool{false, true} {
			t.Run(name, func(t *testing.T) {
				f := newFixture(t)
				f.blocked(partner, alice)
				if mutual {
					f.blocked(alice, partner)
				}
				before := slices.Clone(f.blocks.blocks)
				if err := f.blockUser(as(alice), partner); err != error(inport.Rejection{Reason: inport.ReasonNotFound}) {
					t.Fatalf("拒否が違う: %#v", err)
				}
				if !slices.Equal(f.blocks.blocks, before) {
					t.Errorf("拒否した要求で、保管が変わった: %+v", f.blocks.blocks)
				}
				wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventBlockDenied, Operation: "block_partner", Source: testSource, Actor: alice})
			})
		}
	}

	f := newFixture(t)
	f.blocked(bob, alice)
	if err := f.block(as(alice), ptr(convAliceBob), nil, nil); err != nil {
		t.Fatal(err)
	}
	if f.blocks.index(alice, bob) < 0 || f.blocks.index(bob, alice) < 0 {
		t.Errorf("双方のブロックが、保管されていない: %+v", f.blocks.blocks)
	}
	wantRecorded(t, f.log)
}

// BLK-03〜05: 拒否では、保管しない。参加関係による拒否(CNV-06)だけを、記録する。
func TestBlockPartnerRejections(t *testing.T) {
	denied := []outport.EventKind{outport.EventConversationDenied}
	for name, tt := range map[string]struct {
		conversationID, partner, partnerID *string
		reason                             inport.Reason
		recorded                           []outport.EventKind
	}{
		"BLK-03 会話と相手の両方":        {ptr(convAliceBob), ptr("bob"), ptr(string(bob)), inport.ReasonInvalidInput, nil},
		"BLK-03 会話と識別名":          {ptr(convAliceBob), ptr("bob"), nil, inport.ReasonInvalidInput, nil},
		"BLK-03 会話と識別する値":        {ptr(convAliceBob), nil, ptr(string(bob)), inport.ReasonInvalidInput, nil},
		"BLK-03 指定がない":           {nil, nil, nil, inport.ReasonInvalidInput, nil},
		"BLK-03 識別する値がない":        {nil, ptr("bob"), nil, inport.ReasonInvalidInput, nil},
		"BLK-03 識別名がない":          {nil, nil, ptr(string(bob)), inport.ReasonInvalidInput, nil},
		"BLK-03 は、BLK-04 より先":    {nil, ptr("alice"), nil, inport.ReasonInvalidInput, nil},
		"BLK-03 は、BLK-05 より先":    {ptr("x"), ptr("dave"), ptr("x"), inport.ReasonInvalidInput, nil},
		"BLK-04 自分自身":            {nil, ptr("alice"), ptr(string(alice)), inport.ReasonPartnerIsSelf, nil},
		"BLK-05 居ない識別名":          {nil, ptr("dave"), ptr(string(bob)), inport.ReasonNotFound, nil},
		"BLK-05 形式が正しくない識別名":     {nil, ptr("Bob"), ptr(string(bob)), inport.ReasonNotFound, nil},
		"BLK-05 空の指定":            {nil, ptr(""), ptr(""), inport.ReasonNotFound, nil},
		"BLK-05 別の利用者の値":         {nil, ptr("bob"), ptr(string(carol)), inport.ReasonNotFound, nil},
		"BLK-05 値だけが自分自身":        {nil, ptr("bob"), ptr(string(alice)), inport.ReasonNotFound, nil},
		"BLK-05 識別名だけが自分自身":      {nil, ptr("alice"), ptr(string(bob)), inport.ReasonNotFound, nil},
		"BLK-05 CNV-06 存在しない会話":  {ptr(convUnknown), nil, nil, inport.ReasonNotFound, denied},
		"BLK-05 CNV-06 参加者でない会話": {ptr(convBobCarol), nil, nil, inport.ReasonNotFound, denied},
		"BLK-05 CNV-06 形式の誤り":    {ptr("x"), nil, nil, inport.ReasonNotFound, denied},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			if err := f.block(as(alice), tt.conversationID, tt.partner, tt.partnerID); err != error(inport.Rejection{Reason: tt.reason}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
			if slices.Contains(f.events, "Block") {
				t.Errorf("拒否した要求で、保管した")
			}
			var want []outport.Event
			for _, kind := range tt.recorded {
				want = append(want, outport.Event{At: f.now, Kind: kind, Operation: "block_partner", Source: testSource, Actor: alice})
			}
			wantRecorded(t, f.log, want...)
		})
	}
}

// BLK-02、CMN-11: 利用者ごとに、1時間に30回まで。2つの形を、合わせて数え、後の判定で拒否した要求も、数える。BLK-03 より先に判定する。
func TestBlockPartnerLimit(t *testing.T) {
	f := newFixture(t)
	f.extendSessions()
	first := f.now
	for i := range 10 {
		if err := f.block(as(alice), nil, nil, nil); err != error(inport.Rejection{Reason: inport.ReasonInvalidInput}) {
			t.Fatalf("形の誤りの %d 回目: %v", i+1, err)
		}
		if err := f.block(as(alice), ptr(convAliceBob), nil, nil); err != nil {
			t.Fatalf("会話の識別子の形の %d 回目: %v", i+1, err)
		}
		if err := f.blockUser(as(alice), carol); err != nil {
			t.Fatalf("相手を指定する形の %d 回目: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.block(as(alice), nil, nil, nil), inport.ReasonRateLimited)
	wantRejection(t, f.block(as(alice), ptr(convAliceBob), nil, nil), inport.ReasonRateLimited)
	limited := outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "block_partner", Source: testSource, Actor: alice}
	wantRecorded(t, f.log, limited, limited)
	if err := f.block(as(bob), ptr(convAliceBob), nil, nil); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}
	// 解除には、上限がない。
	if err := f.unblock(as(alice), string(bob)); err != nil {
		t.Errorf("解除を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if err := f.block(as(alice), ptr(convAliceBob), nil, nil); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-07: 保管先の失敗は、拒否ではなく、処理の失敗として返す。
func TestBlockPartnerFailure(t *testing.T) {
	byConversation := func(f *fixture) error { return f.block(as(alice), ptr(convAliceBob), nil, nil) }
	byPartner := func(f *fixture) error { return f.blockUser(as(alice), bob) }
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		run    func(f *fixture) error
	}{
		"会話を引けない":      {func(f *fixture) { f.store.findErr = errInjected }, byConversation},
		"相手を引けない":      {func(f *fixture) { f.accounts.errs["FindByHandle"] = errInjected }, byPartner},
		"向きを引けない":      {func(f *fixture) { f.blocks.errs["Directions"] = errInjected }, byPartner},
		"保管できない":       {func(f *fixture) { f.blocks.errs["Block"] = errInjected }, byPartner},
		"会話の形で、保管できない": {func(f *fixture) { f.blocks.errs["Block"] = errInjected }, byConversation},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tt.inject(f)
			wantFailure(t, tt.run(f))
			if len(f.blocks.blocks) != 0 {
				t.Errorf("失敗した要求で、保管した: %+v", f.blocks.blocks)
			}
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "block_partner", Source: testSource, Actor: alice})
		})
	}
}
