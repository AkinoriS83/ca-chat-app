package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 会話を求める要求の、頻度の上限(CNV-07)。
const (
	findWindow    = time.Hour
	findMaxByUser = 30
)

// FindConversation は、相手との1on1会話を求める(CNV-02)。inport.FindConversation を実装する。
type FindConversation struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.FindConversation = (*FindConversation)(nil)

// NewFindConversation は、FindConversation を作る。now は、現在の時刻を返す関数である。
func NewFindConversation(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *FindConversation {
	return &FindConversation{sessions: sessions, accounts: accounts, store: store, blocks: blocks, limiter: limiter, log: log, now: now}
}

// Execute は、相手のプロフィール、会話が成立しているか、要求を行った利用者が、相手をブロックしているかを返す。
// 成立していないことと、相手をブロックしていることは、拒否ではない。
//
// 判定の順は、ログイン状態(AUTH-03)、頻度の上限(CNV-07)、自分自身(CNV-03)、相手が見つかるか(CNV-04)である。
// 相手が、要求を行った利用者をブロックしている場合は、見つからない。
func (u *FindConversation) Execute(ctx context.Context, in inport.FindConversationInput) (inport.FindConversationOutput, error) {
	now := u.now()
	op := &operation{log: u.log, name: "find_conversation", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.FindConversationOutput{}, err
	}
	if !u.limiter.Allow(now, outport.Limit{Key: "find:user:" + string(op.actor), Window: findWindow, Max: findMaxByUser}) {
		op.record(outport.EventRateLimited)
		return inport.FindConversationOutput{}, reject(inport.ReasonRateLimited)
	}
	partner, pair, err := findPartner(ctx, u.accounts, op, in.Partner)
	if err != nil {
		return inport.FindConversationOutput{}, err
	}
	direction, err := rejectBlockedBy(ctx, u.blocks, op, partner.ID)
	if err != nil {
		return inport.FindConversationOutput{}, err
	}
	conv, found, err := u.store.FindByPair(ctx, pair)
	if err != nil {
		return inport.FindConversationOutput{}, op.fail("会話を引けなかった", err)
	}
	out := inport.FindConversationOutput{Partner: toProfile(partner), Established: found, Blocking: direction.Blocking}
	if found {
		out.ConversationID = conv.ID.String()
	}
	return out, nil
}
