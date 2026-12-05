package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// HistoryReader は、「会話の履歴を読む」ユースケースである(UC-11)。
type HistoryReader struct {
	gate          *SessionGate
	resolver      *peerResolver
	conversations *conversationResolver
	reader        port.ConversationReader
	events        port.EventRecorder
}

// NewHistoryReader は、HistoryReader を作る。
func NewHistoryReader(gate *SessionGate, users port.UserDirectory, reader port.ConversationReader, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *HistoryReader {
	return &HistoryReader{
		gate:          gate,
		resolver:      &peerResolver{users: users, reader: reader, limiter: limiter, rules: rules, clock: clock},
		conversations: &conversationResolver{users: users, reader: reader},
		reader:        reader,
		events:        events,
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
	positions, err := parseHistoryPositions(in.Malformed, in.Before, in.HasBefore, in.After, in.HasAfter)
	if err != nil {
		return ReadHistoryOutput{}, err
	}

	peer, err := h.resolver.resolve(ctx, a, actor, in.Peer, NotFound)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	if !peer.established {
		return ReadHistoryOutput{Messages: []MessageView{}}, nil
	}
	return h.readMessages(ctx, actor, peer.user, peer.conversation, positions)
}

// ReadConversation は、会話の識別子で指定した、成立した会話の履歴を、Read と同じ形で返す(ADR-048)。
// 拒否は、次の順に判定する。ログイン状態 → 形式 → 位置の形式 → 会話の識別子の形式 → 会話が見つからない
// (参加者でない会話を含む)。相手の特定の上限には、数えない。
func (h *HistoryReader) ReadConversation(ctx context.Context, in ReadConversationHistoryInput) (out ReadHistoryOutput, err error) {
	a := begin(h.events, "read conversation history", in.Source)
	defer a.finish(ctx, &err)

	_, actor, err := h.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	positions, err := parseHistoryPositions(in.Malformed, in.Before, in.HasBefore, in.After, in.HasAfter)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	conv, peer, err := h.conversations.resolve(ctx, a, actor, in.Conversation)
	if err != nil {
		return ReadHistoryOutput{}, err
	}
	return h.readMessages(ctx, actor, peer, conv, positions)
}

// historyPositions は、読んだ位置の指定である。
type historyPositions struct {
	before   domain.HistoryPosition
	after    domain.HistoryAfterPosition
	hasAfter bool
}

// parseHistoryPositions は、位置の指定を読む。形式に合わない指定と、before と after の併用は、InvalidInput とする。
func parseHistoryPositions(malformed bool, before string, hasBefore bool, after string, hasAfter bool) (historyPositions, error) {
	if malformed || (hasBefore && hasAfter) {
		return historyPositions{}, rejected(InvalidInput)
	}
	var p historyPositions
	var err error
	if hasBefore {
		p.before, err = domain.ParseHistoryPosition(before)
		if err != nil {
			return historyPositions{}, rejected(InvalidInput)
		}
	}
	if hasAfter {
		p.after, err = domain.ParseHistoryAfterPosition(after)
		if err != nil {
			return historyPositions{}, rejected(InvalidInput)
		}
		p.hasAfter = true
	}
	return p, nil
}

// readMessages は、成立した会話の、位置の指定に当たる1回分を読み、出力を作る。出力は、会話の識別子と、
// 相手のプロフィール(番号を含む)を持つ(ADR-048、ADR-049)。
func (h *HistoryReader) readMessages(ctx context.Context, actor, peer domain.User, conv domain.Conversation, positions historyPositions) (out ReadHistoryOutput, err error) {
	out.Established = true
	out.ConversationID = string(conv.ID)
	out.Peer = toProfileView(peer)

	// 1回分より1件多く読んで、続きの有無を判定する(ADR-029)。判定を、ポートの実装ではなく、ここに置くのは、
	// 保管先の adapter と、テスト用の実装の、2箇所に、同じ判定を持たせないためである。
	var messages []domain.Message
	if positions.hasAfter {
		messages, err = h.reader.ListMessagesAfter(ctx, conv.ID, positions.after, domain.HistoryPageSize+1)
		if err != nil {
			return ReadHistoryOutput{}, err
		}
		out.HasNewer = len(messages) > domain.HistoryPageSize
		if out.HasNewer {
			// 連番の順であり、末尾が、最も新しい。古い方から1回分を返す。
			messages = messages[:domain.HistoryPageSize]
		}
	} else {
		messages, err = h.reader.ListMessages(ctx, conv.ID, positions.before, domain.HistoryPageSize+1)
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
		view, err := toMessageView(msg, actor, peer)
		if err != nil {
			return ReadHistoryOutput{}, err
		}
		out.Messages = append(out.Messages, view)
	}
	return out, nil
}
