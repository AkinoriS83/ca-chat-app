package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Subscribe は、配信を受け始め、その接続の成立と切断から、プレゼンスの変化を届ける(MSG-13、PRES-01、PRES-02、PRES-04)。inport.Subscribe を実装する。
type Subscribe struct {
	sessions outport.Sessions
	store    outport.MessageStore
	blocks   outport.Blocks
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.Subscribe = (*Subscribe)(nil)

// NewSubscribe は、Subscribe を作る。now は、現在の時刻を返す関数である。
func NewSubscribe(sessions outport.Sessions, store outport.MessageStore, blocks outport.Blocks, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *Subscribe {
	return &Subscribe{sessions: sessions, store: store, blocks: blocks, delivery: delivery, log: log, now: now}
}

// Execute は、ログイン状態を確かめ(AUTH-03)、ハンドラーの口を、利用者と、ログイン状態に結び付ける。
// 登録しただけでは、オンラインに数えない(PRES-01)。
//
// 登録の後に、ログイン状態を引き直す。確かめてから、登録するまでの間に、ログアウトか、新しいログインが、
// 無効にすることと、口を終わらせることを済ませていると、口が、残り続けるためである(AUTH-26、ADR-0011)。
func (u *Subscribe) Execute(ctx context.Context, in inport.SubscribeInput, sink inport.DeliverySink) (inport.SubscribeOutput, inport.Subscription, error) {
	op := &operation{log: u.log, name: "subscribe", at: u.now(), source: in.Source}

	session, err := authenticate(ctx, u.sessions, op, in.Token)
	if err != nil {
		return inport.SubscribeOutput{}, inport.Subscription{}, err
	}
	id := u.delivery.Register(session.User, session.ID, &deliverySinkAdapter{sink: sink, session: session, now: u.now})

	_, found, err := findSession(ctx, u.sessions, in.Token)
	if err != nil {
		u.delivery.Remove(id)
		return inport.SubscribeOutput{}, inport.Subscription{}, op.fail("ログイン状態を引き直せなかった", err)
	}
	if !found {
		u.delivery.Remove(id)
		return inport.SubscribeOutput{}, inport.Subscription{}, op.requireLogin()
	}
	conn := &connection{u: u, id: id, session: session, source: in.Source}
	return inport.SubscribeOutput{ExpiresAt: session.ExpiresAt}, inport.Subscription{
		Established:  conn.established,
		Disconnected: conn.disconnected,
		Released:     conn.released,
	}, nil
}

// connection は、1つの配信の接続について、ハンドラーからの知らせを受ける(inport.Subscription)。接続ごとに、1つ作る。
// 知らせは、1つの処理から、順に呼ばれるため、排他を持たない。
type connection struct {
	u       *Subscribe
	id      outport.RegistrationID
	session domain.Session
	// source は、配信の接続を求めた要求の、送信元。
	source string
	// counted は、接続が成り立ち、数え始めたことを示す。
	counted bool
	// releaseAt は、数えるのをやめる時点。切れた接続を、数え続けている間だけ、入る。
	releaseAt time.Time
}

// established は、接続が成り立った時から、数える(PRES-01)。
//
// 登録がない場合(受け付けの間に、ログイン状態が無効になり、終わらされた)は、何もしない。
func (c *connection) established(ctx context.Context) {
	at := c.u.now()
	shift, found := c.u.delivery.Establish(c.id)
	c.counted = found
	if found {
		c.deliver(ctx, at, shift)
	}
}

// disconnected は、切れた接続を、届ける先から外し、数えるのをやめる時点を決める。切れたことを知った時点の30秒後と、
// ログイン状態の期限の、早いほうである(PRES-01、PRES-02)。
//
// 成り立つ前に終わった接続は、除く。数えていないため、変化は、起きない。数え続けるものがない場合は、今の時点を返す。
func (c *connection) disconnected(context.Context) time.Time {
	now := c.u.now()
	if !c.counted {
		c.u.delivery.Remove(c.id)
		return now
	}
	if _, found := c.u.delivery.Disconnect(c.id); !found {
		return now
	}
	c.releaseAt = now.Add(disconnectedCountWindow)
	if c.session.ExpiresAt.Before(c.releaseAt) {
		c.releaseAt = c.session.ExpiresAt
	}
	return c.releaseAt
}

// released は、数えるのをやめる時点を過ぎていれば、登録を除く。時点ちょうどは、過ぎたものとする(PRES-02)。
func (c *connection) released(ctx context.Context) {
	at := c.u.now()
	if c.releaseAt.IsZero() || at.Before(c.releaseAt) {
		return
	}
	if shift, found := c.u.delivery.Remove(c.id); found {
		c.deliver(ctx, at, shift)
	}
}

// deliver は、変わった場合に、変化を届ける。at は、知らせを受けた時点である。記録に使う時刻は、出来事が発生した時刻であり
// (CMN-12)、接続を求めた時からは、最長で、ログイン状態の有効期限まで、離れる。
//
// 操作の名前は、入れない。この操作が、記録を出すのは、宛先を求められなかった場合だけであり、名前は、deliverPresence が入れる。
func (c *connection) deliver(ctx context.Context, at time.Time, shift outport.PresenceShift) {
	op := &operation{log: c.u.log, at: at, source: c.source, actor: c.session.User}
	deliverPresence(ctx, c.u.store, c.u.blocks, c.u.delivery, op, c.session.User, shift)
}

// deliverySinkAdapter は、ハンドラーの口を、出力ポートが定義する口に包む。
// 届けるものを、種類ごとに、端末へ渡すデータ構造に詰め替えて、ハンドラーの口へ渡す。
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
	switch {
	case item.Message != nil:
		pair := item.Message.Conversation.Pair
		a.sink.Deliver(inport.DeliveryOutput{Message: &inport.MessageDeliveryOutput{
			Participants: [2]string{string(pair.Low()), string(pair.High())},
			Message:      toOutput(item.Message.Message),
		}})
	case item.Presence != nil:
		a.sink.Deliver(inport.DeliveryOutput{Presence: &inport.PresenceDeliveryOutput{
			UserID:         string(item.Presence.User),
			PresenceOutput: toPresence(item.Presence.Presence, item.Presence.Revision),
		}})
	}
}

// Terminate は、outport.DeliverySink を実装する。
func (a *deliverySinkAdapter) Terminate() { a.sink.Terminate() }
