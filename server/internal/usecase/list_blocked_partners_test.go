package usecase

import (
	"context"
	"slices"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) listBlocked(caller inport.Caller, after *string) (inport.ListBlockedPartnersOutput, error) {
	return NewListBlockedPartners(f.sessions, f.accounts, f.store, f.blocks, f.log, f.clock).
		Execute(context.Background(), inport.ListBlockedPartnersInput{Caller: caller, After: after})
}

// wantPartners は、一覧の、相手を識別する値、識別名(示さない場合は、"-")、表示名の並びを確かめる。
func wantPartners(t *testing.T, got []inport.PartnerOutput, want ...[3]string) {
	t.Helper()
	flat := make([][3]string, 0, len(got))
	for _, one := range got {
		handle := "-"
		if one.Handle != nil {
			handle = *one.Handle
		}
		flat = append(flat, [3]string{one.ID, handle, one.DisplayName})
	}
	if !slices.Equal(flat, want) {
		t.Errorf("一覧が違う: got %q, want %q", flat, want)
	}
}

// BLK-10: 先頭から、50件までを求め、保管先が返した並びの通りに、その時点のプロフィールを返す。識別名は、会話が成立しており、かつ、
// 相手からブロックされていない場合に限り、示す。読み取りの数は、相手の数に依らない。
func TestListBlockedPartners(t *testing.T) {
	f := newFixture(t)
	f.accounts.find(bob).user.DisplayName = domain.RestoreDisplayName("改めた表示名")
	f.blocked(alice, bob)
	f.blocked(alice, carol)
	// ほかの利用者のブロックは、現れない。
	f.blocked(carol, bob)

	out, err := f.listBlocked(as(alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "ListBlocked", "FindByIDs", "Directions", "EstablishedAmong")
	if f.blocks.listedAfter != nil || f.blocks.listedLimit != 50 {
		t.Errorf("一覧の求め方が違う: after=%v limit=%d", f.blocks.listedAfter, f.blocks.listedLimit)
	}
	wantPartners(t, out.Partners, [3]string{string(carol), "-", "表示名 carol"}, [3]string{string(bob), "bob", "改めた表示名"})
	if out.Next != nil {
		t.Errorf("続きがないのに、位置を返した: %q", *out.Next)
	}

	// 相手からも、ブロックされている。会話が成立していても、いなくても、示さない。
	f.blocked(bob, alice)
	f.blocked(carol, alice)
	out, err = f.listBlocked(as(alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPartners(t, out.Partners, [3]string{string(carol), "-", "表示名 carol"}, [3]string{string(bob), "-", "改めた表示名"})
	wantRecorded(t, f.log)
}

// BLK-10: 続きが残っている場合は、返した最後の相手の位置を返す。その値を指定すると、その位置より後ろを求める。
func TestListBlockedPartnersNext(t *testing.T) {
	f := newFixture(t)
	f.blocked(alice, bob)
	f.blocked(alice, carol)
	f.blocks.listedMore = true
	out, err := f.listBlocked(as(alice), nil)
	if err != nil {
		t.Fatal(err)
	}
	// 保管先が返す時点は、マイクロ秒までであるが、偽の実装は、切り捨てない。位置の文字列で比べる。
	last := domain.BlockListPosition{Partner: bob, BlockedAt: f.now}.String()
	if out.Next == nil || *out.Next != last {
		t.Fatalf("続きの位置が違う: got %v, want %q", out.Next, last)
	}

	f.events, f.blocks.blocks, f.blocks.listedMore = nil, nil, false
	out, err = f.listBlocked(as(alice), out.Next)
	if err != nil {
		t.Fatal(err)
	}
	if f.blocks.listedAfter == nil || f.blocks.listedAfter.String() != last || f.blocks.listedLimit != 50 {
		t.Errorf("続きの求め方が違う: after=%v limit=%d", f.blocks.listedAfter, f.blocks.listedLimit)
	}
	// 相手が居ない場合も、空の並びを返す。相手について、引かない。
	if out.Next != nil || out.Partners == nil || len(out.Partners) != 0 {
		t.Errorf("got %+v", out)
	}
	wantEvents(t, f.events, "FindSession", "ListBlocked")
}

// BLK-11: 続きの位置として、読み取れない値は、保管先に渡さずに、拒否する。記録しない(CMN-12)。
func TestListBlockedPartnersInvalidPosition(t *testing.T) {
	for name, after := range map[string]string{
		"空":               "",
		"区切りがない":          "1",
		"数字でない":           "x_" + string(bob),
		"17桁":             "10000000000000000_" + string(bob),
		"相手がない":           "1_",
		"相手が、制御文字を含む":     "1_" + string(bob) + "\x00",
		"相手が、正しくない UTF-8": "1_\xff",
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			_, err := f.listBlocked(as(alice), &after)
			wantRejection(t, err, inport.ReasonInvalidInput)
			wantEvents(t, f.events, "FindSession")
			wantRecorded(t, f.log)
		})
	}
}

// CMN-07: 保管先の失敗と、居ない相手は、拒否ではなく、処理の失敗として返す。
func TestListBlockedPartnersFailure(t *testing.T) {
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		cause  error
	}{
		"一覧を引けない": {func(f *fixture) { f.blocks.errs["ListBlocked"] = errInjected }, errInjected},
		"相手を引けない": {func(f *fixture) { f.accounts.errs["FindByIDs"] = errInjected }, errInjected},
		"向きを引けない": {func(f *fixture) { f.blocks.errs["Directions"] = errInjected }, errInjected},
		"会話を引けない": {func(f *fixture) { f.store.establishedErr = errInjected }, errInjected},
		"相手が居ない":  {func(f *fixture) { f.accounts.users = nil }, errBlockedMissing},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.blocked(alice, bob)
			tt.inject(f)
			out, err := f.listBlocked(as(alice), nil)
			wantFailureOf(t, err, tt.cause)
			if out.Partners != nil || out.Next != nil {
				t.Errorf("失敗で、一覧を返した: %+v", out)
			}
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "list_blocked_partners", Source: testSource, Actor: alice, Err: tt.cause})
		})
	}
}
