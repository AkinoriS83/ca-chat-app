package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// HistoryReader は、「会話の履歴を読む」ユースケースである(UC-11)。
type HistoryReader struct {
	gate     *SessionGate
	resolver *peerResolver
	reader   port.ConversationReader
	events   port.EventRecorder
}

// NewHistoryReader は、HistoryReader を作る。
func NewHistoryReader(gate *SessionGate, users port.UserDirectory, reader port.ConversationReader, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *HistoryReader {
	return &HistoryReader{
		gate:     gate,
		resolver: &peerResolver{users: users, reader: reader, limiter: limiter, rules: rules, clock: clock},
		reader:   reader,
		events:   events,
	}
}

// Read は、相手との1on1会話の、位置より前のメッセージを、新しい方から1回分(HistoryPageSize 件まで)、
// 連番の順に返す(UC-11、ADR-029)。位置の指定がなければ、最新のメッセージから読む。
// After の指定があれば、その位置より後のメッセージを、古い方から1回分、連番の順に返す(切断からの復帰。RC-08)。
// 成立していない会話は、空の一覧を返す。会話は、成立させない(WS-06)。
// 拒否は、次の順に判定する。ログイン状態 → 位置の形式 → 相手の指定(自分自身、上限、相手が居ない)。
// 位置の形式による拒否は、相手の指定より先であり、相手の特定の上限に、数えない(CH-14)。
// 相手の指定が、識別名の規則を満たさない場合は、相手が居ない場合として扱う。
func (h *HistoryReader) Read(ctx context.Context, in ReadHistoryInput) (out ReadHistoryOutput, err error) {
	a := begin(h.events, "read history", in.Source)
	defer a.finish(ctx, &err)

	_, actor, err := h.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	if in.Malformed || (in.HasBefore && in.HasAfter) {
		return ReadHistoryOutput{}, rejected(InvalidInput)
	}
	var position domain.HistoryPosition
	if in.HasBefore {
		position, err = domain.ParseHistoryPosition(in.Before)
		if err != nil {
			return ReadHistoryOutput{}, rejected(InvalidInput)
		}
	}
	var afterPosition domain.HistoryAfterPosition
	if in.HasAfter {
		afterPosition, err = domain.ParseHistoryAfterPosition(in.After)
		if err != nil {
			return ReadHistoryOutput{}, rejected(InvalidInput)
		}
	}

	peer, err := h.resolver.resolve(ctx, a, actor, in.Peer, NotFound)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	if !peer.established {
		return ReadHistoryOutput{Messages: []MessageView{}}, nil
	}

	// 1回分より1件多く読んで、続きの有無を判定する(ADR-029)。判定を、ポートの実装ではなく、ここに置くのは、
	// 保管先の adapter と、テスト用の実装の、2箇所に、同じ判定を持たせないためである。
	var messages []domain.Message
	if in.HasAfter {
		messages, err = h.reader.ListMessagesAfter(ctx, peer.conversation.ID, afterPosition, domain.HistoryPageSize+1)
		if err != nil {
			return ReadHistoryOutput{}, err
		}
		out.HasNewer = len(messages) > domain.HistoryPageSize
		if out.HasNewer {
			// 連番の順であり、末尾が、最も新しい。古い方から1回分を返す。
			messages = messages[:domain.HistoryPageSize]
		}
	} else {
		messages, err = h.reader.ListMessages(ctx, peer.conversation.ID, position, domain.HistoryPageSize+1)
		if err != nil {
			return ReadHistoryOutput{}, err
		}
		out.HasOlder = len(messages) > domain.HistoryPageSize
		if out.HasOlder {
			// 連番の順であり、先頭が、最も古い。
			messages = messages[len(messages)-domain.HistoryPageSize:]
		}
	}

	out.Messages = make([]MessageView, 0, len(messages))
	for _, msg := range messages {
		view, err := toMessageView(msg, actor, peer.user)
		if err != nil {
			return ReadHistoryOutput{}, err
		}
		out.Messages = append(out.Messages, view)
	}
	return out, nil
}
