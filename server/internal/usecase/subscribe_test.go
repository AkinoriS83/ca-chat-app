package usecase

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// fakeSink は、入力ポートが定義する口の、偽の実装。
type fakeSink struct {
	delivered  []inport.DeliveryOutput
	terminated int
}

func (f *fakeSink) Deliver(out inport.DeliveryOutput) { f.delivered = append(f.delivered, out) }
func (f *fakeSink) Terminate()                        { f.terminated++ }

func (f *fixture) subscribe(caller inport.Caller, sink inport.DeliverySink) (inport.SubscribeOutput, inport.Subscription, error) {
	return NewSubscribe(f.sessions, f.store, f.blocks, f.delivery, f.log, f.clock).Execute(context.Background(), inport.SubscribeInput{Caller: caller}, sink)
}

// MSG-13、AUTH-26: ハンドラーの口を包んで、利用者と、ログイン状態に結び付ける。登録の後に、ログイン状態を引き直す。
func TestSubscribe(t *testing.T) {
	f := newFixture(t)
	sink := &fakeSink{}
	out, sub, err := f.subscribe(as(carol), sink)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "Register", "FindSession")
	if f.delivery.registeredUser != carol || f.delivery.registeredSession != sessionOf(carol) {
		t.Fatalf("結び付けたものが違う: %q %v", f.delivery.registeredUser, f.delivery.registeredSession)
	}
	if !out.ExpiresAt.Equal(f.now.Add(time.Hour)) {
		t.Errorf("期限が違う: %v", out.ExpiresAt)
	}

	// 包んだ口は、参加者の2人と、メッセージを、端末へ渡すデータ構造に詰め替えて、ハンドラーの口へ渡す。
	msg := historyMessages()[0]
	conv := domain.Conversation{ID: msg.Conversation, Pair: mustPair(t, bob, alice)}
	item := outport.Delivered{Message: &outport.DeliveredMessage{Conversation: conv, Message: msg}}
	f.delivery.registeredSink.Deliver(item)
	want := inport.MessageDeliveryOutput{Participants: [2]string{string(alice), string(bob)}, Message: toOutput(msg)}
	if len(sink.delivered) != 1 || sink.delivered[0].Message == nil || *sink.delivered[0].Message != want || sink.delivered[0].Presence != nil {
		t.Fatalf("ハンドラーの口に、渡した内容が違う: %+v", sink.delivered)
	}

	// PRES-04: プレゼンスの変化は、変わった利用者、変わった後のプレゼンス、順を示す値を渡す。
	for presence, online := range map[domain.Presence]bool{domain.Online: true, domain.Offline: false} {
		sink.delivered = nil
		f.delivery.registeredSink.Deliver(outport.Delivered{Presence: &outport.DeliveredPresence{User: bob, Presence: presence, Revision: 7}})
		want := inport.PresenceDeliveryOutput{UserID: string(bob), PresenceOutput: inport.PresenceOutput{Online: online, Revision: 7}}
		if len(sink.delivered) != 1 || sink.delivered[0].Presence == nil || *sink.delivered[0].Presence != want || sink.delivered[0].Message != nil {
			t.Fatalf("ハンドラーの口に、渡したプレゼンスが違う: %+v", sink.delivered)
		}
	}

	// どちらも入っていないものを、受け取った場合は、何もしない。
	f.delivery.registeredSink.Deliver(outport.Delivered{})
	if len(sink.delivered) != 1 {
		t.Errorf("届けるものがないのに、渡した: %+v", sink.delivered)
	}

	// 終わりは、そのまま伝える。
	f.delivery.registeredSink.Terminate()
	if sink.terminated != 1 {
		t.Errorf("終わりを、伝えた回数が違う: %d", sink.terminated)
	}

	// 受け付けに至らなかった接続が終わると、登録を除く。
	sub.Disconnected(context.Background())
	if !slices.Equal(f.delivery.removed, []outport.RegistrationID{f.delivery.registeredID}) {
		t.Fatalf("除いた登録が違う: got %v, want %v だけ", f.delivery.removed, f.delivery.registeredID)
	}
	wantRecorded(t, f.log)
}

// AUTH-24、AUTH-26: 届ける時点が、期限の直前であれば届け、期限ちょうどから、届けない。
func TestSubscribeDoesNotDeliverAfterExpiry(t *testing.T) {
	f := newFixture(t)
	sink := &fakeSink{}
	out, _, err := f.subscribe(as(alice), sink)
	if err != nil {
		t.Fatal(err)
	}
	msg := historyMessages()[0]
	conv := domain.Conversation{ID: msg.Conversation, Pair: mustPair(t, alice, bob)}
	items := []outport.Delivered{
		{Message: &outport.DeliveredMessage{Conversation: conv, Message: msg}},
		{Presence: &outport.DeliveredPresence{User: bob, Presence: domain.Online, Revision: 1}},
	}
	deliver := func() {
		for _, item := range items {
			f.delivery.registeredSink.Deliver(item)
		}
	}
	f.now = out.ExpiresAt.Add(-time.Nanosecond)
	deliver()
	if len(sink.delivered) != len(items) {
		t.Errorf("期限の直前に、届けない")
	}
	for _, at := range []time.Time{out.ExpiresAt, out.ExpiresAt.Add(time.Hour)} {
		f.now = at
		deliver()
	}
	if len(sink.delivered) != len(items) {
		t.Errorf("期限を過ぎた後に、届けた")
	}
}

// AUTH-26: 確かめてから、登録するまでの間に、ログイン状態が無効になっていた場合、口が残らない。
func TestSubscribeRechecksAfterRegister(t *testing.T) {
	f := newFixture(t)
	f.delivery.onRegister = func() { f.sessions.remove(sessionOf(alice)) }
	_, sub, err := f.subscribe(as(alice), &fakeSink{})
	wantRejection(t, err, inport.ReasonLoginRequired)
	if sub.Established != nil || sub.Disconnected != nil || sub.Released != nil || len(f.delivery.removed) != 1 || len(f.delivery.registrations) != 0 {
		t.Errorf("登録が、残っている: 除いた登録 %v", f.delivery.removed)
	}
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventLoginRequired, Operation: "subscribe", Source: testSource, Actor: alice})

	f = newFixture(t)
	f.delivery.onRegister = func() { f.sessions.errs["FindSession"] = errInjected }
	_, _, err = f.subscribe(as(alice), &fakeSink{})
	wantFailure(t, err)
	if len(f.delivery.removed) != 1 {
		t.Errorf("失敗の後に、登録が、残っている")
	}
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "subscribe", Source: testSource, Actor: alice})
	// 数えていない登録を除いても、変化は、起きない。
	if len(f.delivery.presences) != 0 {
		t.Errorf("変化を、届けた: %+v", f.delivery.presences)
	}
}
