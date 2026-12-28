package memdelivery

import (
	"sync"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const (
	alice domain.UserID = "alice"
	bob   domain.UserID = "bob"
	carol domain.UserID = "carol"
)

// ログイン状態。alice は、2つの端末で、ログインしている。
var (
	aliceSession1 = domain.RestoreSessionID("alice-1")
	aliceSession2 = domain.RestoreSessionID("alice-2")
	bobSession    = domain.RestoreSessionID("bob-1")
	carolSession  = domain.RestoreSessionID("carol-1")
)

// conv は、届ける会話。配信のアダプターは、参加者と、宛先を、照らさない。
var conv = domain.Conversation{ID: domain.RestoreConversationID("11111111-1111-4111-8111-111111111111"), Pair: domain.RestorePair(alice, bob)}

// fakeSink は、出力ポートが定義する口の、偽の実装。渡されたメッセージと、終わりを伝えられた回数を覚える。
type fakeSink struct {
	mu         sync.Mutex
	received   []domain.Message
	convs      []domain.Conversation
	terminated int
	// onDeliver と、onTerminate は、呼ばれた時に呼ぶ。nil でもよい。
	onDeliver, onTerminate func()
}

func (f *fakeSink) Terminate() {
	f.mu.Lock()
	f.terminated++
	f.mu.Unlock()
	if f.onTerminate != nil {
		f.onTerminate()
	}
}

func (f *fakeSink) Deliver(conv domain.Conversation, msg domain.Message) {
	f.mu.Lock()
	f.received = append(f.received, msg)
	f.convs = append(f.convs, conv)
	f.mu.Unlock()
	if f.onDeliver != nil {
		f.onDeliver()
	}
}

func (f *fakeSink) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.received)
}

func message(position domain.Position) domain.Message {
	return domain.Message{
		Conversation: domain.RestoreConversationID("11111111-1111-4111-8111-111111111111"),
		Position:     position,
		Sender:       alice,
		Body:         domain.RestoreBody("本文"),
	}
}

func wantCounts(t *testing.T, want map[string]int, sinks map[string]*fakeSink) {
	t.Helper()
	for name, sink := range sinks {
		if got := sink.count(); got != want[name] {
			t.Errorf("%s が受け取った数が違う: got %d, want %d", name, got, want[name])
		}
	}
}

// MSG-13: 宛先の利用者に結び付いた、すべての口へ渡す。宛先でない利用者の口には、渡さない。
func TestDeliverToRecipients(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"alice1": {}, "alice2": {}, "bob": {}, "carol": {}}
	r.Register(alice, aliceSession1, sinks["alice1"])
	r.Register(alice, aliceSession2, sinks["alice2"])
	r.Register(bob, bobSession, sinks["bob"])
	r.Register(carol, carolSession, sinks["carol"])

	msg := message(7)
	r.Deliver([]domain.UserID{alice, bob}, conv, msg)

	wantCounts(t, map[string]int{"alice1": 1, "alice2": 1, "bob": 1, "carol": 0}, sinks)
	if bob := sinks["bob"]; bob.received[0] != msg || bob.convs[0] != conv {
		t.Errorf("渡した内容が違う: %+v %+v", bob.convs[0], bob.received[0])
	}
}

// 口が登録されていない利用者を、宛先にしても、何も起きない。
func TestDeliverToUnregisteredUser(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{bob, carol}, conv, message(1))
	r.Deliver(nil, conv, message(2))

	if got := sink.count(); got != 0 {
		t.Errorf("宛先でない口に、渡した: %d", got)
	}
}

// unregister は、その口だけを除く。何度呼んでもよい。
func TestUnregisterRemovesOnlyThatSink(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"first": {}, "second": {}}
	unregisterFirst := r.Register(alice, aliceSession1, sinks["first"])
	unregisterSecond := r.Register(alice, aliceSession1, sinks["second"])

	unregisterFirst()
	unregisterFirst()
	r.Deliver([]domain.UserID{alice}, conv, message(1))
	wantCounts(t, map[string]int{"first": 0, "second": 1}, sinks)

	// 解除した後に、同じ口を、登録し直せる。先の unregister は、新しい登録を除かない。
	r.Register(alice, aliceSession1, sinks["first"])
	unregisterFirst()
	r.Deliver([]domain.UserID{alice}, conv, message(2))
	wantCounts(t, map[string]int{"first": 1, "second": 2}, sinks)

	unregisterSecond()
	r.Deliver([]domain.UserID{alice}, conv, message(3))
	wantCounts(t, map[string]int{"first": 2, "second": 2}, sinks)
}

// 同じ口を、同じ利用者に、2度登録すると、登録ごとに渡す。解除は、登録ごとである。
func TestRegisterSameSinkTwice(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	unregister := r.Register(alice, aliceSession1, sink)
	r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{alice}, conv, message(1))
	if got := sink.count(); got != 2 {
		t.Fatalf("受け取った数が違う: got %d, want 2", got)
	}
	unregister()
	r.Deliver([]domain.UserID{alice}, conv, message(2))
	if got := sink.count(); got != 3 {
		t.Errorf("解除の後に、受け取った数が違う: got %d, want 3", got)
	}
}

// 排他を持ったまま、口を呼ばない。口が、渡された中で、解除と登録を呼んでも、止まらない。
func TestSinkMayCallRegistryWhileDelivering(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	late := &fakeSink{}
	var unregister func()
	sink.onDeliver = func() {
		unregister()
		r.Register(bob, bobSession, late)
	}
	unregister = r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{alice}, conv, message(1))
	r.Deliver([]domain.UserID{alice, bob}, conv, message(2))

	if got := sink.count(); got != 1 {
		t.Errorf("解除した口が受け取った数が違う: got %d, want 1", got)
	}
	if got := late.count(); got != 1 {
		t.Errorf("後から登録した口が受け取った数が違う: got %d, want 1", got)
	}
}

// AUTH-26: ログイン状態に結び付いた、すべての口を除き、終わりを、1度だけ伝える。同じ利用者の、別のログイン状態の口は、残る。
func TestTerminate(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"画面1": {}, "画面2": {}, "別の端末": {}, "bob": {}}
	unregister := r.Register(alice, aliceSession1, sinks["画面1"])
	r.Register(alice, aliceSession1, sinks["画面2"])
	r.Register(alice, aliceSession2, sinks["別の端末"])
	r.Register(bob, bobSession, sinks["bob"])

	r.Terminate(aliceSession1)
	r.Terminate(aliceSession1)
	// 当たる口がない場合は、何もしない。
	r.Terminate(carolSession)
	r.Deliver([]domain.UserID{alice, bob}, conv, message(1))
	wantCounts(t, map[string]int{"画面1": 0, "画面2": 0, "別の端末": 1, "bob": 1}, sinks)
	for name, want := range map[string]int{"画面1": 1, "画面2": 1, "別の端末": 0, "bob": 0} {
		if got := sinks[name].terminated; got != want {
			t.Errorf("%s に、終わりを伝えた回数が違う: got %d, want %d", name, got, want)
		}
	}
	// 終わった後に、解除を呼んでもよい。
	unregister()
}

// 終わりを伝える時も、排他を持ったままでない。先に除くため、口が、伝えられた中で配信しても、届かない。
func TestSinkMayCallRegistryWhileTerminating(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	unregister := r.Register(alice, aliceSession1, sink)
	sink.onTerminate = func() {
		unregister()
		r.Deliver([]domain.UserID{alice}, conv, message(1))
	}
	r.Terminate(aliceSession1)
	if sink.terminated != 1 || sink.count() != 0 {
		t.Errorf("終わり %d回、配信 %d件", sink.terminated, sink.count())
	}
}

// 登録、解除、配信、終わりを、同時に行える(-race で、並行の誤りを確かめる)。
func TestConcurrentUse(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				unregister := r.Register(alice, aliceSession1, &fakeSink{})
				r.Deliver([]domain.UserID{alice, bob}, conv, message(1))
				r.Terminate(aliceSession1)
				unregister()
			}
		}()
	}
	wg.Wait()

	sink := &fakeSink{}
	r.Register(alice, aliceSession1, sink)
	r.Deliver([]domain.UserID{alice}, conv, message(2))
	if got := sink.count(); got != 1 {
		t.Errorf("受け取った数が違う: got %d, want 1", got)
	}
}
