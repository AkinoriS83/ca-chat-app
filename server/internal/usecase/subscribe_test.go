package usecase

import (
	"context"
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

func (f *fixture) subscribe(caller inport.Caller, sink inport.DeliverySink) (inport.SubscribeOutput, func(), error) {
	return NewSubscribe(f.sessions, f.delivery, f.log, f.clock).Execute(context.Background(), inport.SubscribeInput{Caller: caller}, sink)
}

// MSG-13、AUTH-26: ハンドラーの口を包んで、利用者と、ログイン状態に結び付ける。登録の後に、ログイン状態を引き直す。
func TestSubscribe(t *testing.T) {
	f := newFixture(t)
	sink := &fakeSink{}
	out, unsubscribe, err := f.subscribe(as(carol), sink)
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
	f.delivery.registeredSink.Deliver(conv, msg)
	want := inport.DeliveryOutput{Participants: [2]string{string(alice), string(bob)}, Message: toOutput(msg)}
	if len(sink.delivered) != 1 || sink.delivered[0] != want {
		t.Fatalf("ハンドラーの口に、渡した内容が違う: %+v", sink.delivered)
	}

	// 終わりは、そのまま伝える。
	f.delivery.registeredSink.Terminate()
	if sink.terminated != 1 {
		t.Errorf("終わりを、伝えた回数が違う: %d", sink.terminated)
	}

	unsubscribe()
	if f.delivery.unregisterCalls != 1 {
		t.Fatalf("解除の回数: got %d, want 1", f.delivery.unregisterCalls)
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
	f.now = out.ExpiresAt.Add(-time.Nanosecond)
	f.delivery.registeredSink.Deliver(conv, msg)
	if len(sink.delivered) != 1 {
		t.Errorf("期限の直前に、届けない")
	}
	for _, at := range []time.Time{out.ExpiresAt, out.ExpiresAt.Add(time.Hour)} {
		f.now = at
		f.delivery.registeredSink.Deliver(conv, msg)
	}
	if len(sink.delivered) != 1 {
		t.Errorf("期限を過ぎた後に、届けた")
	}
}

// AUTH-26: 確かめてから、登録するまでの間に、ログイン状態が無効になっていた場合、口が残らない。
func TestSubscribeRechecksAfterRegister(t *testing.T) {
	f := newFixture(t)
	f.delivery.onRegister = func() { f.sessions.remove(sessionOf(alice)) }
	_, unsubscribe, err := f.subscribe(as(alice), &fakeSink{})
	wantRejection(t, err, inport.ReasonLoginRequired)
	if unsubscribe != nil || f.delivery.unregisterCalls != 1 {
		t.Errorf("登録が、残っている: 解除 %d回", f.delivery.unregisterCalls)
	}
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventLoginRequired, Operation: "subscribe", Source: testSource, Actor: alice})

	f = newFixture(t)
	f.delivery.onRegister = func() { f.sessions.errs["FindSession"] = errInjected }
	_, _, err = f.subscribe(as(alice), &fakeSink{})
	wantFailure(t, err)
	if f.delivery.unregisterCalls != 1 {
		t.Errorf("失敗の後に、登録が、残っている")
	}
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "subscribe", Source: testSource, Actor: alice})
}
