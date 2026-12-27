package usecase

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// fakeSink は、入力ポートが定義する口の、偽の実装。
type fakeSink struct {
	delivered []inport.MessageOutput
}

func (f *fakeSink) Deliver(out inport.MessageOutput) { f.delivered = append(f.delivered, out) }

// MSG-13: 利用者を確かめ、ハンドラーの口を包んで、利用者に結び付ける。
func TestSubscribe(t *testing.T) {
	f := newFixture(t)
	sink := &fakeSink{}
	unsubscribe, err := NewSubscribe(f.users, f.delivery).Execute(context.Background(), inport.SubscribeInput{Actor: "carol"}, sink)
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "Register")
	if f.delivery.registeredUser != carol {
		t.Fatalf("結び付けた利用者が違う: %q", f.delivery.registeredUser)
	}

	// 包んだ口は、ドメインのメッセージを、端末へ渡すデータ構造に詰め替えて、ハンドラーの口へ渡す。
	msg := historyMessages()[0]
	f.delivery.registeredSink.Deliver(msg)
	if len(sink.delivered) != 1 || sink.delivered[0] != toOutput(msg) {
		t.Fatalf("ハンドラーの口に、渡した内容が違う: %+v", sink.delivered)
	}

	// 返した関数は、配信の登録を、解除する。
	unsubscribe()
	if f.delivery.unregisterCalls != 1 {
		t.Fatalf("解除の回数: got %d, want 1", f.delivery.unregisterCalls)
	}
}

// AUTH-03: 利用者を確かめられない接続は、登録しない。
func TestSubscribeRejections(t *testing.T) {
	for name, actor := range map[string]string{"名乗りがない": "", "当たらない利用者": "dave"} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			unsubscribe, err := NewSubscribe(f.users, f.delivery).Execute(context.Background(), inport.SubscribeInput{Actor: actor}, &fakeSink{})
			wantRejection(t, err, inport.ReasonUnknownUser)
			wantEvents(t, f.events)
			if unsubscribe != nil {
				t.Fatalf("拒否したのに、解除の関数を返した")
			}
		})
	}
}
