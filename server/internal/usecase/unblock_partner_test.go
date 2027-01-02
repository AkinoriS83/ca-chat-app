package usecase

import (
	"context"
	"slices"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) unblock(caller inport.Caller, partnerID string) error {
	return NewUnblockPartner(f.sessions, f.blocks, f.log, f.clock).
		Execute(context.Background(), inport.UnblockPartnerInput{Caller: caller, PartnerID: partnerID})
}

// BLK-06: 自分のブロックだけを消す。相手からのブロックと、ほかの相手へのブロックは、残る。相手からブロックされていても、結果は、同じである。
// 記録しない。
func TestUnblockPartner(t *testing.T) {
	for name, blockedBy := range map[string]bool{"一方": false, "双方": true} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.blocked(alice, carol)
			if blockedBy {
				f.blocked(bob, alice)
			}
			rest := slices.Clone(f.blocks.blocks)
			f.blocked(alice, bob)
			if err := f.unblock(as(alice), string(bob)); err != nil {
				t.Fatal(err)
			}
			wantEvents(t, f.events, "FindSession", "Unblock")
			if !slices.Equal(f.blocks.blocks, rest) {
				t.Errorf("残ったものが違う: got %+v, want %+v", f.blocks.blocks, rest)
			}
			// BLK-07: 2度目の解除は、ブロックしていない相手の解除である。
			wantRejection(t, f.unblock(as(alice), string(bob)), inport.ReasonNotFound)
			wantRecorded(t, f.log)
		})
	}
}

// BLK-07: どの場合も、同じ値で拒否し、記録しない。読み取れない値は、保管先に渡さない。
func TestUnblockPartnerNotBlocking(t *testing.T) {
	for name, tt := range map[string]struct {
		partnerID string
		asked     bool
	}{
		"ブロックしていない相手":   {string(carol), true},
		"自分をブロックしている相手": {string(bob), true},
		"自分自身":        {string(alice), true},
		"居ない利用者":      {"id-dave", true},
		"識別名":         {"carol", true},
		"値がない":        {"", false},
		"U+0000 を含む":  {string(carol) + "\x00", false},
		"制御文字を含む":     {string(carol) + "\n", false},
		"正しくない UTF-8": {"\xff", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.blocked(bob, alice)
			f.blocked(bob, carol)
			before := slices.Clone(f.blocks.blocks)
			if err := f.unblock(as(alice), tt.partnerID); err != error(inport.Rejection{Reason: inport.ReasonNotFound}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
			if asked := slices.Contains(f.events, "Unblock"); asked != tt.asked {
				t.Errorf("保管先に渡したかどうかが違う: got %v, want %v", asked, tt.asked)
			}
			if !slices.Equal(f.blocks.blocks, before) {
				t.Errorf("ほかの利用者のブロックが、変わった: %+v", f.blocks.blocks)
			}
			wantRecorded(t, f.log)
		})
	}
}

// CMN-07: 保管先の失敗は、拒否ではなく、処理の失敗として返す。
func TestUnblockPartnerFailure(t *testing.T) {
	f := newFixture(t)
	f.blocked(alice, bob)
	f.blocks.errs["Unblock"] = errInjected
	wantFailure(t, f.unblock(as(alice), string(bob)))
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "unblock_partner", Source: testSource, Actor: alice})
}
