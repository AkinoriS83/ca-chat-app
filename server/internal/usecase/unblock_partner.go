package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// UnblockPartner は、ブロックを解除する(BLK-06)。inport.UnblockPartner を実装する。
//
// 解除は、相手にも、要求を行った利用者の、ほかの画面にも、届けない(BLK-09)。配信の出力ポートを、受け取らない。
type UnblockPartner struct {
	sessions outport.Sessions
	blocks   outport.Blocks
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.UnblockPartner = (*UnblockPartner)(nil)

// NewUnblockPartner は、UnblockPartner を作る。now は、現在の時刻を返す関数である。
func NewUnblockPartner(sessions outport.Sessions, blocks outport.Blocks, log outport.EventLog, now func() time.Time) *UnblockPartner {
	return &UnblockPartner{sessions: sessions, blocks: blocks, log: log, now: now}
}

// Execute は、要求を行った利用者が、相手をブロックしていることの保管を消す。相手からのブロックは、変えず、結果にも現れない。
//
// 値がない、読み取れない、ブロックしていない、利用者が居ない、のどの場合も、同じ理由で拒否する(BLK-07)。その拒否と、解除したことを、
// 記録しない。
func (u *UnblockPartner) Execute(ctx context.Context, in inport.UnblockPartnerInput) error {
	op := &operation{log: u.log, name: "unblock_partner", at: u.now(), source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return err
	}
	partner, err := domain.ParseUserID(in.PartnerID)
	if err != nil {
		return reject(inport.ReasonNotFound)
	}
	removed, err := u.blocks.Unblock(ctx, op.actor, partner)
	if err != nil {
		return op.fail("ブロックを解除できなかった", err)
	}
	if !removed {
		return reject(inport.ReasonNotFound)
	}
	return nil
}
