package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Subscribe は、配信を受け始める(MSG-13)。inport.Subscribe を実装する。
type Subscribe struct {
	users    outport.Users
	delivery outport.Delivery
}

var _ inport.Subscribe = (*Subscribe)(nil)

// NewSubscribe は、Subscribe を作る。
func NewSubscribe(users outport.Users, delivery outport.Delivery) *Subscribe {
	return &Subscribe{users: users, delivery: delivery}
}

// Execute は、利用者を確かめ(AUTH-03)、ハンドラーの口を、利用者に結び付ける。
// unsubscribe は、その口の登録を解除する。何度呼んでもよい。
func (u *Subscribe) Execute(_ context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (func(), error) {
	actor, err := resolveActor(u.users, in.Actor)
	if err != nil {
		return nil, err
	}
	return u.delivery.Register(actor, deliverySinkAdapter{sink: sink}), nil
}

// deliverySinkAdapter は、ハンドラーの口を、出力ポートが定義する口に包む。
// ドメインのメッセージを、端末へ渡すデータ構造に詰め替えて、ハンドラーの口へ渡す。
type deliverySinkAdapter struct {
	sink inport.DeliverySink
}

// Deliver は、outport.MessageSink を実装する。
func (a deliverySinkAdapter) Deliver(msg domain.Message) {
	a.sink.Deliver(toOutput(msg))
}
