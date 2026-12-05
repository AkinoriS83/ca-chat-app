package usecase

import (
	"context"
	"errors"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// errStoredMessageMissing は、重複した送信と判定されたのに、保管済みのメッセージが見つからないことを示す。
var errStoredMessageMissing = errors.New("usecase: stored message for duplicate send is missing")

// MessageSender は、「メッセージを送る」ユースケースである(UC-09)。
type MessageSender struct {
	gate          *SessionGate
	resolver      *peerResolver
	conversations *conversationResolver
	users         port.UserDirectory
	reader        port.ConversationReader
	tx            port.Transactor
	delivery      port.MessageDelivery
	presence      port.PresenceDelivery
	limiter       port.AttemptLimiter
	rules         domain.LimitRules
	clock         port.Clock
	events        port.EventRecorder
}

// NewMessageSender は、MessageSender を作る。
func NewMessageSender(gate *SessionGate, users port.UserDirectory, reader port.ConversationReader, tx port.Transactor, delivery port.MessageDelivery, presence port.PresenceDelivery, limiter port.AttemptLimiter, rules domain.LimitRules, clock port.Clock, events port.EventRecorder) *MessageSender {
	return &MessageSender{
		gate:          gate,
		resolver:      &peerResolver{users: users, reader: reader, limiter: limiter, rules: rules, clock: clock},
		conversations: &conversationResolver{users: users, reader: reader},
		users:         users,
		reader:        reader,
		tx:            tx,
		delivery:      delivery,
		presence:      presence,
		limiter:       limiter,
		rules:         rules,
		clock:         clock,
		events:        events,
	}
}

// Send は、メッセージを保管し、配信する。
// 拒否は、次の順に判定する。ログイン状態 → 形式 → 本文 → 送信の識別子の形式 → 自分自身 → 上限(相手の特定) →
// 相手が居ない → 別の会話との一致 → 上限(送信の頻度)(仕様「メッセージを送る」「上限」「送信の頻度の上限」)。
// 相手の指定が、識別名の規則を満たさない場合は、相手が居ない場合として扱う。
func (s *MessageSender) Send(ctx context.Context, in SendMessageInput) (out SendMessageOutput, err error) {
	a := begin(s.events, "send message", in.Source)
	defer a.finish(ctx, &err)

	_, actor, err := s.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return SendMessageOutput{}, err
	}
	// 形式に合わない要求は、ログイン状態の確認のすぐ後に、ほかの手順より先に、拒否する。
	if in.Malformed {
		return SendMessageOutput{}, rejected(InvalidInput)
	}

	body, err := domain.NewBody(in.Body)
	if err != nil {
		return SendMessageOutput{}, rejected(InvalidBody)
	}

	sendID, err := domain.ParseSendID(in.SendID)
	if err != nil {
		return SendMessageOutput{}, rejected(InvalidInput)
	}

	resolved, err := s.resolver.resolve(ctx, a, actor, in.Peer, NotFound)
	if err != nil {
		return SendMessageOutput{}, err
	}
	return s.store(ctx, a, actor, resolved.user, resolved.pair, sendID, body)
}

// SendToConversation は、会話の識別子で指定した、成立した会話に、メッセージを保管し、配信する(ADR-048)。
// 拒否は、次の順に判定する。ログイン状態 → 形式 → 会話の識別子の形式 → 会話が見つからない(参加者でない会話を
// 含む) → 本文 → 送信の識別子の形式 → 別の会話との一致 → 上限(送信の頻度)(DD-17)。相手の特定の上限には、数えない。
func (s *MessageSender) SendToConversation(ctx context.Context, in SendConversationMessageInput) (out SendMessageOutput, err error) {
	a := begin(s.events, "send conversation message", in.Source)
	defer a.finish(ctx, &err)

	_, actor, err := s.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return SendMessageOutput{}, err
	}
	if in.Malformed {
		return SendMessageOutput{}, rejected(InvalidInput)
	}
	conv, peer, err := s.conversations.resolve(ctx, a, actor, in.Conversation)
	if err != nil {
		return SendMessageOutput{}, err
	}
	body, err := domain.NewBody(in.Body)
	if err != nil {
		return SendMessageOutput{}, rejected(InvalidBody)
	}
	sendID, err := domain.ParseSendID(in.SendID)
	if err != nil {
		return SendMessageOutput{}, rejected(InvalidInput)
	}
	return s.store(ctx, a, actor, peer, conv.Pair, sendID, body)
}

// store は、相手を定めた後の手順である。送信の頻度を数え、会話を成立させて(既に成立していれば、その会話)、
// 追記し、配信する。
func (s *MessageSender) store(ctx context.Context, a *attempt, actor, peer domain.User, pair domain.DirectPair, sendID domain.SendID, body domain.Body) (SendMessageOutput, error) {
	// 送信の頻度を数える(CH-D4)。ほかの理由による拒否は、ここより前に返り、数えない。
	// 保管済みのメッセージの送り直しであるかは、追記の中でしか分からないため、先に数え、送り直しであれば、
	// 数えた1回を戻す。
	limit := s.rules.MessageSendByUser(actor.ID)
	exceeded, admitted, err := s.limiter.Admit(ctx, s.clock.Now(), limit)
	if err != nil {
		return SendMessageOutput{}, err
	}
	if !admitted {
		// 保管済みのメッセージの送り直しは、上限に達している間も、完了を示す(拒否すると、上限が解けた後に、
		// 同じメッセージが、新しい送信として、2通保管される)。別の会話との一致は、その理由で拒否する。
		existing, found, err := s.reader.FindMessageBySend(ctx, actor.ID, sendID)
		if err != nil {
			return SendMessageOutput{}, err
		}
		if found {
			return s.settleDuplicate(ctx, actor, peer, pair, existing)
		}
		a.limitExceeded(ctx, exceeded)
		return SendMessageOutput{}, rejected(RateLimited)
	}

	// 会話の成立、追記の直列化、メッセージの追記を、一体として行う(ADR-012)。
	// 関数の中では、渡された操作のほかに、ポートを呼ばない。
	var stored domain.Message
	err = s.tx.InTransaction(ctx, func(ctx context.Context, w port.ConversationWriter) error {
		conv, err := w.EstablishDirect(ctx, pair)
		if err != nil {
			return err
		}
		if err := w.SerializeAppends(ctx, conv.ID); err != nil {
			return err
		}
		stored, err = w.AppendMessage(ctx, conv.ID, actor.ID, sendID, body)
		return err
	})
	if errors.Is(err, port.ErrDuplicateSend) {
		// 保管済みのメッセージの送り直しは、数えない。数えた1回を戻す。
		if err := s.limiter.Forgive(ctx, limit); err != nil {
			return SendMessageOutput{}, err
		}
		return s.completeDuplicate(ctx, actor, peer, pair, sendID)
	}
	if err != nil {
		// 保管に失敗した送信は、完了として示さず、配信しない(WS-31)。数えた1回は、戻さない(CH-18)。
		return SendMessageOutput{}, err
	}

	// 会話が成立した場合は、保管が確定した後に、2人を読み直し、その値で配信する(ADR-049)。成立の前と、成立と
	// 前後して確定した変更を、配信が運ぶためである。保管済みのメッセージの送り直しは、ここを通らない。
	deliverActor, deliverPeer := actor, peer
	if stored.First() {
		deliverActor = s.reload(ctx, a, actor)
		deliverPeer = s.reload(ctx, a, peer)
	}

	// 配信は、保管が確定した後に行う。配信の時点で、期限を過ぎたログイン状態による接続には、届かない。
	s.delivery.Deliver(ctx, s.clock.Now(), []domain.User{deliverActor, deliverPeer}, stored)
	// 会話が成立した場合は、双方の端末に、相手のプレゼンスを届ける(ADR-040)。
	if stored.First() {
		s.presence.Introduce(ctx, s.clock.Now(), stored.ConversationID, actor.ID, peer.ID)
	}

	view, err := toMessageView(stored, actor, peer)
	if err != nil {
		return SendMessageOutput{}, err
	}
	return SendMessageOutput{Message: view}, nil
}

// reload は、会話の成立のときに、参加者を読み直す(ADR-049)。読み直せなかった場合は、保管の前に読んだ値を返す。
// エラーは、操作を完了としたまま、手順の名前で記録する(届けられなかった変更と同じ扱いになる)。
func (s *MessageSender) reload(ctx context.Context, a *attempt, before domain.User) domain.User {
	user, found, err := s.users.FindByID(ctx, before.ID)
	if err != nil {
		a.failed(ctx, "reload participants", err)
		return before
	}
	if !found {
		return before
	}
	return user
}

// completeDuplicate は、重複した送信を扱う(ADR-009、ADR-012)。
// トランザクションが取り消された後に、その外で、保管済みのメッセージを取得する。
func (s *MessageSender) completeDuplicate(ctx context.Context, actor, peer domain.User, pair domain.DirectPair, sendID domain.SendID) (SendMessageOutput, error) {
	existing, found, err := s.reader.FindMessageBySend(ctx, actor.ID, sendID)
	if err != nil {
		return SendMessageOutput{}, err
	}
	if !found {
		return SendMessageOutput{}, errStoredMessageMissing
	}
	return s.settleDuplicate(ctx, actor, peer, pair, existing)
}

// settleDuplicate は、保管済みのメッセージが、指定した会話のものであれば、配信せずに、完了を示す。
// 別の会話のものであれば、拒否する。
func (s *MessageSender) settleDuplicate(ctx context.Context, actor, peer domain.User, pair domain.DirectPair, existing domain.Message) (SendMessageOutput, error) {
	conv, found, err := s.reader.FindDirect(ctx, pair)
	if err != nil {
		return SendMessageOutput{}, err
	}
	if !found || conv.ID != existing.ConversationID {
		return SendMessageOutput{}, rejected(InvalidInput)
	}

	view, err := toMessageView(existing, actor, peer)
	if err != nil {
		return SendMessageOutput{}, err
	}
	return SendMessageOutput{Message: view}, nil
}
