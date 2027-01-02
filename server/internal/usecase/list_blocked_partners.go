package usecase

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// blockedLimit は、ブロックしている相手の一覧の、1回の件数(BLK-10)。要求からは、変えられない。
const blockedLimit = 50

// errBlockedMissing は、ブロックしている相手が、居ない。利用者は、除かれないため、起きないはずである。
var errBlockedMissing = errors.New("ブロックしている相手が、居ない")

// ListBlockedPartners は、ブロックしている相手の一覧を取得する(BLK-10)。inport.ListBlockedPartners を実装する。
type ListBlockedPartners struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.ListBlockedPartners = (*ListBlockedPartners)(nil)

// NewListBlockedPartners は、ListBlockedPartners を作る。now は、現在の時刻を返す関数である。
func NewListBlockedPartners(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, log outport.EventLog, now func() time.Time) *ListBlockedPartners {
	return &ListBlockedPartners{sessions: sessions, accounts: accounts, store: store, blocks: blocks, log: log, now: now}
}

// Execute は、要求を行った利用者がブロックしている相手を、ブロックした時点が新しい順に返す。居ないことは、拒否ではない。
//
// 判定の順は、ログイン状態(AUTH-03)、続きの位置(BLK-11)である。
func (u *ListBlockedPartners) Execute(ctx context.Context, in inport.ListBlockedPartnersInput) (inport.ListBlockedPartnersOutput, error) {
	op := &operation{log: u.log, name: "list_blocked_partners", at: u.now(), source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.ListBlockedPartnersOutput{}, err
	}
	var after *domain.BlockListPosition
	if in.After != nil {
		position, err := domain.ParseBlockListPosition(*in.After)
		if err != nil {
			return inport.ListBlockedPartnersOutput{}, reject(inport.ReasonInvalidInput)
		}
		after = &position
	}
	blocked, more, err := u.blocks.ListBlocked(ctx, op.actor, after, blockedLimit)
	if err != nil {
		return inport.ListBlockedPartnersOutput{}, op.fail("ブロックしている相手の一覧を引けなかった", err)
	}
	described, err := u.describe(ctx, op, blocked)
	if err != nil {
		return inport.ListBlockedPartnersOutput{}, err
	}
	out := inport.ListBlockedPartnersOutput{Partners: described}
	if more {
		next := blocked[len(blocked)-1].Position().String()
		out.Next = &next
	}
	return out, nil
}

// describe は、ブロックしている相手を、並びの通りに、端末へ渡すデータ構造に詰める。
//
// 識別名を示すのは、会話が成立しており、かつ、相手が、要求を行った利用者をブロックしていない場合だけである。プロフィール、向き、会話が
// 成立している相手は、その時点の値を、相手ごとに引かず、まとめて引く。相手が居なければ、引かない。
func (u *ListBlockedPartners) describe(ctx context.Context, op *operation, blocked []domain.BlockedPartner) ([]inport.PartnerOutput, error) {
	described := make([]inport.PartnerOutput, 0, len(blocked))
	if len(blocked) == 0 {
		return described, nil
	}
	ids := make([]domain.UserID, 0, len(blocked))
	for _, one := range blocked {
		ids = append(ids, one.Partner)
	}
	partners, err := u.accounts.FindByIDs(ctx, ids)
	if err != nil {
		return nil, op.fail("ブロックしている相手を引けなかった", err)
	}
	directions, err := u.blocks.Directions(ctx, op.actor, ids)
	if err != nil {
		return nil, op.fail("ブロックの向きを引けなかった", err)
	}
	established, err := u.store.EstablishedAmong(ctx, op.actor, ids)
	if err != nil {
		return nil, op.fail("会話が成立している相手を引けなかった", err)
	}
	for _, id := range ids {
		partner, found := partners[id]
		if !found {
			return nil, op.fail("ブロックしている相手を引けなかった", errBlockedMissing)
		}
		showsHandle := directions[id].ShowsHandle() && slices.Contains(established, id)
		described = append(described, toPartnerProfile(partner, showsHandle))
	}
	return described, nil
}
