package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// ブロックの要求の、頻度の上限(BLK-02)。相手を識別する値を得ていた者が、識別名を確かめる手段になることを、抑える。
const (
	blockWindow    = time.Hour
	blockMaxByUser = 30
)

// BlockPartner は、相手をブロックする(BLK-01)。inport.BlockPartner を実装する。
//
// ブロックは、相手にも、要求を行った利用者の、ほかの画面にも、届けない(BLK-09)。配信の出力ポートを、受け取らない。
type BlockPartner struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.BlockPartner = (*BlockPartner)(nil)

// NewBlockPartner は、BlockPartner を作る。now は、現在の時刻を返す関数である。
func NewBlockPartner(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *BlockPartner {
	return &BlockPartner{sessions: sessions, accounts: accounts, store: store, blocks: blocks, limiter: limiter, log: log, now: now}
}

// Execute は、相手をブロックしていることを、保管する。既にブロックしていた場合は、何も変わらない。
//
//   - 判定の順は、ログイン状態(AUTH-03)、頻度の上限(BLK-02)、要求の形(BLK-03)、自分自身(BLK-04)、相手、または、会話が
//     見つかるか(BLK-05)である。頻度の上限は、2つの形を、合わせて数える。
//   - 会話の識別子を指定する形では、相手が、要求を行った利用者をブロックしていても、受け付ける。向きを、引かない。
//   - ブロックしたことを、記録しない。
func (u *BlockPartner) Execute(ctx context.Context, in inport.BlockPartnerInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "block_partner", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return err
	}
	if !u.limiter.Allow(now, outport.Limit{Key: "block:user:" + string(op.actor), Window: blockWindow, Max: blockMaxByUser}) {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	// BLK-03: 会話と相手の、一方だけがある。相手の指定は、識別名と、相手を識別する値の、両方がある。
	hasPartner := in.Partner != nil || in.PartnerID != nil
	if (in.ConversationID != nil) == hasPartner || (in.Partner == nil) != (in.PartnerID == nil) {
		return reject(inport.ReasonInvalidInput)
	}

	var partner domain.UserID
	if hasPartner {
		// 相手を指定する形。保管するのは、利用者を識別する値であり、引いた後に、識別名が替わっても、相手は、変わらない(ADR-0021)。
		pair, err := findSpecifiedPartner(ctx, u.accounts, op, *in.Partner, *in.PartnerID)
		if err != nil {
			return err
		}
		partner = pair.Other(op.actor)
		if _, err := rejectBlockedBy(ctx, u.blocks, op, partner); err != nil {
			return err
		}
	} else {
		// 会話を指定する形。もう一方の参加者を、相手とする。
		conv, err := findJoinedConversation(ctx, u.store, op, *in.ConversationID)
		if err != nil {
			return err
		}
		partner = conv.Pair.Other(op.actor)
	}

	if err := u.blocks.Block(ctx, op.actor, partner, now); err != nil {
		return op.fail("ブロックを保管できなかった", err)
	}
	return nil
}
