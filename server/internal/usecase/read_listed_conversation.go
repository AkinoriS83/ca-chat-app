package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// errConversationEmpty は、成立している会話に、メッセージがない。会話は、メッセージとともに成立するため、起きないはずである。
var errConversationEmpty = errors.New("会話に、メッセージがない")

// ReadListedConversation は、一覧の1件分を取得する(CNV-13)。inport.ReadListedConversation を実装する。
type ReadListedConversation struct {
	sessions outport.Sessions
	accounts outport.Accounts
	store    outport.MessageStore
	blocks   outport.Blocks
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.ReadListedConversation = (*ReadListedConversation)(nil)

// NewReadListedConversation は、ReadListedConversation を作る。now は、現在の時刻を返す関数である。
func NewReadListedConversation(sessions outport.Sessions, accounts outport.Accounts, store outport.MessageStore, blocks outport.Blocks, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *ReadListedConversation {
	return &ReadListedConversation{sessions: sessions, accounts: accounts, store: store, blocks: blocks, delivery: delivery, log: log, now: now}
}

// Execute は、会話について、一覧の1件と同じ内容を、その時点の値で返す。
//
// 判定の順は、ログイン状態(AUTH-03)、会話(CNV-14)である。
func (u *ReadListedConversation) Execute(ctx context.Context, in inport.ReadListedConversationInput) (inport.ListedConversationOutput, error) {
	op := &operation{log: u.log, name: "read_listed_conversation", at: u.now(), source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.ListedConversationOutput{}, err
	}
	conv, err := findJoinedConversation(ctx, u.store, op, in.ConversationID)
	if err != nil {
		return inport.ListedConversationOutput{}, err
	}
	at, found, err := u.store.LastSentAt(ctx, conv.ID)
	if err == nil && !found {
		err = errConversationEmpty
	}
	if err != nil {
		return inport.ListedConversationOutput{}, op.fail("最後の送信の日時を引けなかった", err)
	}
	described, err := describeListed(ctx, u.accounts, u.blocks, u.delivery, op, []domain.ListedConversation{{Conversation: conv, LastSentAt: at}})
	if err != nil {
		return inport.ListedConversationOutput{}, err
	}
	return described[0], nil
}
