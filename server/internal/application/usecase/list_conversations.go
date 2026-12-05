package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ConversationLister は、「会話の一覧を取得する」ユースケースである(UC-10)。
type ConversationLister struct {
	gate   *SessionGate
	reader port.ConversationReader
	events port.EventRecorder
}

// NewConversationLister は、ConversationLister を作る。
func NewConversationLister(gate *SessionGate, reader port.ConversationReader, events port.EventRecorder) *ConversationLister {
	return &ConversationLister{gate: gate, reader: reader, events: events}
}

// List は、利用者が参加する、成立した1on1会話を、最後のメッセージの日時が新しい順に、
// 1回分(ConversationListPageSize 件まで)返す(ADR-029)。続きがある場合は、続きを始める位置を返す。
// 位置の指定がなければ、先頭から読む。拒否は、ログイン状態 → 位置の形式 の順に判定する。
// 上限は、数えない(CH-D4)。
func (l *ConversationLister) List(ctx context.Context, in ListConversationsInput) (out ListConversationsOutput, err error) {
	a := begin(l.events, "list conversations", in.Source)
	defer a.finish(ctx, &err)

	_, actor, err := l.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return ListConversationsOutput{}, err
	}
	if in.Malformed {
		return ListConversationsOutput{}, rejected(InvalidInput)
	}
	var position domain.ConversationListPosition
	if in.HasCursor {
		position, err = domain.ParseConversationListPosition(in.Cursor)
		if err != nil {
			return ListConversationsOutput{}, rejected(InvalidInput)
		}
	}

	// 1回分より1件多く読んで、続きの有無を判定する(ADR-029。判定を、ここに置く理由は、HistoryReader.Read と同じ)。
	summaries, err := l.reader.ListDirectConversations(ctx, actor.ID, position, domain.ConversationListPageSize+1)
	if err != nil {
		return ListConversationsOutput{}, err
	}
	next := ""
	if len(summaries) > domain.ConversationListPageSize {
		summaries = summaries[:domain.ConversationListPageSize]
		last := summaries[len(summaries)-1]
		next = domain.ConversationListPosition{LastMessageAt: last.LastMessageAt, ID: last.ID}.String()
	}

	views := make([]ConversationView, 0, len(summaries))
	for _, s := range summaries {
		views = append(views, ConversationView{
			ConversationID: string(s.ID),
			Peer:           toProfileView(s.Peer),
			LastMessageSeq: s.LastMessageSeq,
			LastMessageAt:  s.LastMessageAt,
		})
	}
	return ListConversationsOutput{Conversations: views, NextCursor: next}, nil
}
