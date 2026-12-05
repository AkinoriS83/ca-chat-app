package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errConversationPeerMissing は、成立した会話の相手が、見つからないことを示す。フェーズ1では、利用者を消さないため、
// 起こらない。完了できなかったものとして扱う。
var errConversationPeerMissing = errors.New("usecase: conversation peer is missing")

// conversationResolver は、識別子による指定(ADR-048)を扱う手順である。履歴と送信の、識別子による指定が使う。
// 相手の特定の上限には、数えない(PF-13)。
type conversationResolver struct {
	users  port.UserDirectory
	reader port.ConversationReader
}

// resolve は、確認済みの利用者(actor)と、会話の識別子の指定を受けて、会話と、その会話の相手を返す。
// 拒否は、次の順に判定する。会話の識別子の形式(InvalidInput) → 会話が見つからない(NotFound)。
// 参加者でない会話は、存在しない会話と同じ NotFound とし、認可の拒否を記録する(PF-16、DD-18)。
func (r *conversationResolver) resolve(ctx context.Context, a *attempt, actor domain.User, raw string) (domain.Conversation, domain.User, error) {
	id, err := domain.ParseConversationID(raw)
	if err != nil {
		return domain.Conversation{}, domain.User{}, rejected(InvalidInput)
	}
	conv, found, err := r.reader.FindConversation(ctx, id)
	if err != nil {
		return domain.Conversation{}, domain.User{}, err
	}
	if !found {
		return domain.Conversation{}, domain.User{}, rejected(NotFound)
	}
	var peerID domain.UserID
	switch actor.ID {
	case conv.Pair.Low():
		peerID = conv.Pair.High()
	case conv.Pair.High():
		peerID = conv.Pair.Low()
	default:
		a.record(ctx, domain.EventAuthorizationDenied)
		return domain.Conversation{}, domain.User{}, rejected(NotFound)
	}
	peer, found, err := r.users.FindByID(ctx, peerID)
	if err != nil {
		return domain.Conversation{}, domain.User{}, err
	}
	if !found {
		return domain.Conversation{}, domain.User{}, errConversationPeerMissing
	}
	return conv, peer, nil
}
