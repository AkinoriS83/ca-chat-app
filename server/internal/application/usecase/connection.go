package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ConnectionKeeper は、「リアルタイムの接続を受け付ける」と「接続の終わりを受ける」ユースケースである。
type ConnectionKeeper struct {
	gate     *SessionGate
	registry port.ConnectionRegistry
	reader   port.ConversationReader
	tracker  port.PresenceTracker
	delivery port.PresenceDelivery
	clock    port.Clock
	events   port.EventRecorder
}

// NewConnectionKeeper は、ConnectionKeeper を作る。
func NewConnectionKeeper(gate *SessionGate, registry port.ConnectionRegistry, reader port.ConversationReader, tracker port.PresenceTracker, delivery port.PresenceDelivery, clock port.Clock, events port.EventRecorder) *ConnectionKeeper {
	return &ConnectionKeeper{gate: gate, registry: registry, reader: reader, tracker: tracker, delivery: delivery, clock: clock, events: events}
}

// Accept は、ログイン状態を確かめた後に、接続を、ログイン状態と対応付けて、配信の宛先として登録する。
// 会話を共有する利用者の、プレゼンスの一覧を返す(ADR-040)。接続によって、利用者がオンラインになった場合は、
// 会話を共有する利用者に届ける。
func (k *ConnectionKeeper) Accept(ctx context.Context, in AcceptConnectionInput) (out AcceptConnectionOutput, err error) {
	a := begin(k.events, "accept connection", in.Source)
	defer a.finish(ctx, &err)

	session, _, err := k.gate.verify(ctx, a, in.Actor)
	if err != nil {
		return AcceptConnectionOutput{}, err
	}
	// 形式に合わない要求は、ログイン状態の確認のすぐ後に、拒否する。接続は、登録しない。
	if in.Malformed {
		return AcceptConnectionOutput{}, rejected(InvalidInput)
	}
	cameOnline := k.registry.Register(ctx, session, in.Connection)

	// 登録した後に、もう一度確かめる。確かめてから登録するまでの間に、ログアウトが行われると、
	// 登録が、接続を閉じる処理の後になり、無効なログイン状態の接続が、期限まで残るためである。
	// 受け付けずに戻る場合は、登録を取り消す。猶予には、入れない(ADR-039)。
	// 確かめ直しが読んだ利用者を、本人のプロフィールとし、以後の手順も、その利用者で行う。登録より前に読んだ値は、
	// 使わない。登録より後に確定した変更の配信は、知らせの後に届く(ADR-049)。
	_, user, err := k.gate.verify(ctx, a, in.Actor)
	if err != nil {
		k.registry.Cancel(ctx, in.Connection)
		return AcceptConnectionOutput{}, err
	}

	// 会話を共有する利用者を読む。読めなければ、受け付けない(端末は、再接続を、やり直す)。
	// 1回の読み取りを、プレゼンスの一覧と、変化の宛先の、両方に使う(ADR-041)。
	peers, err := k.reader.ListDirectPeers(ctx, user.ID)
	if err != nil {
		k.registry.Cancel(ctx, in.Connection)
		return AcceptConnectionOutput{}, err
	}
	// オンラインの配信は、確かめ直しより後に行う。無効になったログイン状態による接続のために、届けないためである。
	// 変化を届ける手順(PresenceAnnouncer)を通さないのは、利用者と宛先を、既に得ているためである(ADR-041)。
	if cameOnline {
		k.delivery.Announce(ctx, k.clock.Now(), user.ID, peers)
	}

	users := make([]domain.User, len(peers))
	for i, p := range peers {
		users[i] = p.User
	}
	presences := k.tracker.Lookup(ctx, users)
	views := make([]PresenceView, len(presences))
	for i, p := range presences {
		views[i] = toPresenceView(peers[i].Conversation, p)
	}
	return AcceptConnectionOutput{Self: toProfileView(user), Presences: views}, nil
}

// Close は、接続の終わりである。接続を、時刻の源から得た時刻から、猶予の間にある接続とする(ADR-039)。
func (k *ConnectionKeeper) Close(ctx context.Context, in CloseConnectionInput) {
	k.registry.Unregister(ctx, in.Connection, k.clock.Now())
}
