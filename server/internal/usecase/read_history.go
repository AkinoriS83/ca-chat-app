package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// historyLimit は、履歴の、1回の件数(MSG-15)。要求からは、変えられない。
const historyLimit = 50

// ReadHistory は、会話の履歴を取得する(MSG-15)。inport.ReadHistory を実装する。
type ReadHistory struct {
	users outport.Users
	store outport.MessageStore
}

var _ inport.ReadHistory = (*ReadHistory)(nil)

// NewReadHistory は、ReadHistory を作る。
func NewReadHistory(users outport.Users, store outport.MessageStore) *ReadHistory {
	return &ReadHistory{users: users, store: store}
}

// Execute は、履歴を、順序の昇順で返す。
//
// 判定の順は、利用者(AUTH-03)、会話(MSG-16)、起点(MSG-17)である。
// 起点の形式が正しくない場合と、起点が、その会話のメッセージに当たらない場合は、同じ理由で拒否する。
func (u *ReadHistory) Execute(ctx context.Context, in inport.ReadHistoryInput) (inport.ReadHistoryOutput, error) {
	actor, err := resolveActor(u.users, in.Actor)
	if err != nil {
		return inport.ReadHistoryOutput{}, err
	}
	conv, err := findJoinedConversation(ctx, u.store, actor, in.ConversationID)
	if err != nil {
		return inport.ReadHistoryOutput{}, err
	}
	var before *domain.Position
	if in.Before != nil {
		position, err := domain.ParsePosition(*in.Before)
		if err != nil {
			return inport.ReadHistoryOutput{}, reject(inport.ReasonInvalidInput)
		}
		before = &position
	}
	msgs, more, anchorFound, err := u.store.History(ctx, conv.ID, before, historyLimit)
	if err != nil {
		return inport.ReadHistoryOutput{}, failure("履歴を引けなかった", err)
	}
	if !anchorFound {
		return inport.ReadHistoryOutput{}, reject(inport.ReasonInvalidInput)
	}
	out := inport.ReadHistoryOutput{Messages: make([]inport.MessageOutput, 0, len(msgs)), HasMore: more}
	for _, msg := range msgs {
		out.Messages = append(out.Messages, toOutput(msg))
	}
	return out, nil
}
