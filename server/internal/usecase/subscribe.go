package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Subscribe は、配信を受け始める(MSG-13)。inport.Subscribe を実装する。
type Subscribe struct {
	sessions outport.Sessions
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.Subscribe = (*Subscribe)(nil)

// NewSubscribe は、Subscribe を作る。now は、現在の時刻を返す関数である。
func NewSubscribe(sessions outport.Sessions, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *Subscribe {
	return &Subscribe{sessions: sessions, delivery: delivery, log: log, now: now}
}

// Execute は、ログイン状態を確かめ(AUTH-03)、ハンドラーの口を、利用者と、ログイン状態に結び付ける。
// unsubscribe は、その口の登録を解除する。何度呼んでもよい。
//
// 登録の後に、ログイン状態を引き直す。確かめてから、登録するまでの間に、ログアウトか、新しいログインが、
// 無効にすることと、口を終わらせることを済ませていると、口が、残り続けるためである(AUTH-26、ADR-0011)。
func (u *Subscribe) Execute(ctx context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (inport.SubscribeOutput, func(), error) {
	op := &operation{log: u.log, name: "subscribe", at: u.now(), source: in.Source}

	session, err := authenticate(ctx, u.sessions, op, in.Token)
	if err != nil {
		return inport.SubscribeOutput{}, nil, err
	}
	id := u.delivery.Register(session.User, session.ID, &deliverySinkAdapter{sink: sink, session: session, now: u.now})
	unsubscribe := func() { u.delivery.Remove(id) }

	_, found, err := findSession(ctx, u.sessions, in.Token)
	if err != nil {
		unsubscribe()
		return inport.SubscribeOutput{}, nil, op.fail("ログイン状態を引き直せなかった", err)
	}
	if !found {
		unsubscribe()
		return inport.SubscribeOutput{}, nil, op.requireLogin()
	}
	return inport.SubscribeOutput{ExpiresAt: session.ExpiresAt}, unsubscribe, nil
}

// deliverySinkAdapter は、ハンドラーの口を、出力ポートが定義する口に包む。
// ドメインの値を、端末へ渡すデータ構造に詰め替えて、ハンドラーの口へ渡す。
type deliverySinkAdapter struct {
	sink    inport.DeliverySink
	session domain.Session
	now     func() time.Time
}

// Deliver は、outport.DeliverySink を実装する。届ける時点で、ログイン状態の期限を過ぎていれば、届けない(AUTH-26)。
func (a *deliverySinkAdapter) Deliver(item outport.Delivered) {
	if a.session.ExpiredAt(a.now()) {
		return
	}
	if item.Message == nil {
		return
	}
	pair := item.Message.Conversation.Pair
	a.sink.Deliver(inport.DeliveryOutput{
		Participants: [2]string{string(pair.Low()), string(pair.High())},
		Message:      toOutput(item.Message.Message),
	})
}

// Terminate は、outport.DeliverySink を実装する。
func (a *deliverySinkAdapter) Terminate() { a.sink.Terminate() }
