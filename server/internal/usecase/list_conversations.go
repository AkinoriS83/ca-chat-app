package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// listLimit は、会話の一覧の、1回の件数(CNV-08)。要求からは、変えられない。
const listLimit = 50

// ListConversations は、会話の一覧を取得する(CNV-08)。inport.ListConversations を実装する。
type ListConversations struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.ListConversations = (*ListConversations)(nil)

// NewListConversations は、ListConversations を作る。now は、現在の時刻を返す関数である。
func NewListConversations(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *ListConversations {
	return &ListConversations{sessions: sessions, accounts: accounts, store: store, delivery: delivery, log: log, now: now}
}

// Execute は、要求を行った利用者の会話を、最後の送信の日時が新しい順に返す。会話がないことは、拒否ではない。
//
// 判定の順は、ログイン状態(AUTH-03)、続きの位置(CNV-11)である。
func (u *ListConversations) Execute(ctx context.Context, in inport.ListConversationsInput) (inport.ListConversationsOutput, error) {
	op := &operation{log: u.log, name: "list_conversations", at: u.now(), source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.ListConversationsOutput{}, err
	}
	var after *domain.ListPosition
	if in.After != nil {
		position, err := domain.ParseListPosition(*in.After)
		if err != nil {
			return inport.ListConversationsOutput{}, reject(inport.ReasonInvalidInput)
		}
		after = &position
	}
	listed, more, err := u.store.ListByParticipant(ctx, op.actor, after, listLimit)
	if err != nil {
		return inport.ListConversationsOutput{}, op.fail("会話の一覧を引けなかった", err)
	}
	out := inport.ListConversationsOutput{Conversations: make([]inport.ListedConversationOutput, 0, len(listed))}
	for _, one := range listed {
		described, err := describeListed(ctx, u.accounts, u.delivery, op, one)
		if err != nil {
			return inport.ListConversationsOutput{}, err
		}
		out.Conversations = append(out.Conversations, described)
	}
	if more {
		next := listed[len(listed)-1].Position().String()
		out.Next = &next
	}
	return out, nil
}
