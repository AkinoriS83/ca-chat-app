package memdelivery

import (
	"cmp"
	"slices"
	"sync"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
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

// fakeSink は、出力ポートが定義する口の、偽の実装。渡されたものと、終わりを伝えられた回数を覚える。
type fakeSink struct {
	mu         sync.Mutex
	received   []outport.Delivered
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

func (f *fakeSink) Deliver(item outport.Delivered) {
	f.mu.Lock()
	f.received = append(f.received, item)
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

// message は、届けるメッセージを返す。
func message(position domain.Position) outport.Delivered {
	return outport.Delivered{Message: &outport.DeliveredMessage{
		Conversation: conv,
		Message:      domain.Message{Conversation: conv.ID, Position: position, Sender: alice, Body: domain.RestoreBody("本文")},
	}}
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

	// 中身を見ずに、そのまま渡す。プレゼンスの変化も、同じ操作で渡す。
	msg := message(7)
	change := outport.Delivered{Presence: &outport.DeliveredPresence{User: carol, Presence: domain.Online, Revision: 9}}
	r.Deliver([]domain.UserID{alice, bob}, msg)
	r.Deliver([]domain.UserID{bob}, change)

	wantCounts(t, map[string]int{"alice1": 1, "alice2": 1, "bob": 2, "carol": 0}, sinks)
	if bob := sinks["bob"]; bob.received[0] != msg || bob.received[1] != change {
		t.Errorf("渡した内容が違う: %+v", bob.received)
	}
}

// 口が登録されていない利用者を、宛先にしても、何も起きない。
func TestDeliverToUnregisteredUser(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{bob, carol}, message(1))
	r.Deliver(nil, message(2))

	if got := sink.count(); got != 0 {
		t.Errorf("宛先でない口に、渡した: %d", got)
	}
}

// Remove は、その登録だけを除く。除いた後に呼んでも、何も起きない。
func TestRemoveOnlyThatRegistration(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"first": {}, "second": {}}
	first := r.Register(alice, aliceSession1, sinks["first"])
	second := r.Register(alice, aliceSession1, sinks["second"])

	r.Remove(first)
	r.Remove(first)
	r.Deliver([]domain.UserID{alice}, message(1))
	wantCounts(t, map[string]int{"first": 0, "second": 1}, sinks)

	// 除いた後に、同じ口を、登録し直せる。先の登録を識別する値は、新しい登録を除かない。
	r.Register(alice, aliceSession1, sinks["first"])
	r.Remove(first)
	r.Deliver([]domain.UserID{alice}, message(2))
	wantCounts(t, map[string]int{"first": 1, "second": 2}, sinks)

	r.Remove(second)
	r.Deliver([]domain.UserID{alice}, message(3))
	wantCounts(t, map[string]int{"first": 2, "second": 2}, sinks)
}

// 同じ口を、同じ利用者に、2度登録すると、登録ごとに渡す。除くのも、登録ごとである。
func TestRegisterSameSinkTwice(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	id := r.Register(alice, aliceSession1, sink)
	r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{alice}, message(1))
	if got := sink.count(); got != 2 {
		t.Fatalf("受け取った数が違う: got %d, want 2", got)
	}
	r.Remove(id)
	r.Deliver([]domain.UserID{alice}, message(2))
	if got := sink.count(); got != 3 {
		t.Errorf("除いた後に、受け取った数が違う: got %d, want 3", got)
	}
}

// 排他を持ったまま、口を呼ばない。口が、渡された中で、除く操作と、登録を呼んでも、止まらない。
func TestSinkMayCallRegistryWhileDelivering(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	late := &fakeSink{}
	var id outport.RegistrationID
	sink.onDeliver = func() {
		r.Remove(id)
		r.Register(bob, bobSession, late)
	}
	id = r.Register(alice, aliceSession1, sink)

	r.Deliver([]domain.UserID{alice}, message(1))
	r.Deliver([]domain.UserID{alice, bob}, message(2))

	if got := sink.count(); got != 1 {
		t.Errorf("除いた口が受け取った数が違う: got %d, want 1", got)
	}
	if got := late.count(); got != 1 {
		t.Errorf("後から登録した口が受け取った数が違う: got %d, want 1", got)
	}
}

// AUTH-26: ログイン状態に結び付いた、すべての口を除き、終わりを、1度だけ伝える。同じ利用者の、別のログイン状態の口は、残る。
func TestTerminate(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"画面1": {}, "画面2": {}, "別の端末": {}, "bob": {}}
	id := r.Register(alice, aliceSession1, sinks["画面1"])
	r.Register(alice, aliceSession1, sinks["画面2"])
	r.Register(alice, aliceSession2, sinks["別の端末"])
	r.Register(bob, bobSession, sinks["bob"])

	r.Terminate(aliceSession1)
	r.Terminate(aliceSession1)
	// 当たる口がない場合は、何もしない。
	r.Terminate(carolSession)
	r.Deliver([]domain.UserID{alice, bob}, message(1))
	wantCounts(t, map[string]int{"画面1": 0, "画面2": 0, "別の端末": 1, "bob": 1}, sinks)
	for name, want := range map[string]int{"画面1": 1, "画面2": 1, "別の端末": 0, "bob": 0} {
		if got := sinks[name].terminated; got != want {
			t.Errorf("%s に、終わりを伝えた回数が違う: got %d, want %d", name, got, want)
		}
	}
	// 終わった後に、除く操作を呼んでもよい。
	r.Remove(id)
}

// 終わりを伝える時も、排他を持ったままでない。先に除くため、口が、伝えられた中で配信しても、届かない。
func TestSinkMayCallRegistryWhileTerminating(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	id := r.Register(alice, aliceSession1, sink)
	sink.onTerminate = func() {
		r.Remove(id)
		r.Deliver([]domain.UserID{alice}, message(1))
	}
	r.Terminate(aliceSession1)
	if sink.terminated != 1 || sink.count() != 0 {
		t.Errorf("終わり %d回、配信 %d件", sink.terminated, sink.count())
	}
}

// 登録、除く操作、配信、終わりを、同時に行える(-race で、並行の誤りを確かめる)。
func TestConcurrentUse(t *testing.T) {
	r := New()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				id := r.Register(alice, aliceSession1, &fakeSink{})
				r.Deliver([]domain.UserID{alice, bob}, message(1))
				r.Terminate(aliceSession1)
				r.Remove(id)
			}
		}()
	}
	wg.Wait()

	sink := &fakeSink{}
	r.Register(alice, aliceSession1, sink)
	r.Deliver([]domain.UserID{alice}, message(2))
	if got := sink.count(); got != 1 {
		t.Errorf("受け取った数が違う: got %d, want 1", got)
	}
}

// wantShift は、登録を変える操作の結果の、前と後の数を確かめ、順を示す値が、prev から、1つ進んだことを確かめて、その値を返す。
func wantShift(t *testing.T, got outport.PresenceShift, found bool, before, after int, prev outport.Revision) outport.Revision {
	t.Helper()
	want := outport.PresenceShift{Before: before, After: after, Revision: prev + 1}
	if !found || got != want {
		t.Fatalf("登録を変えた結果が違う: got %+v found=%v, want %+v", got, found, want)
	}
	return got.Revision
}

// wantCountOf は、数える登録の数と、順を示す値を確かめる。
func wantCountOf(t *testing.T, r *Registry, user domain.UserID, counted int, revision outport.Revision) {
	t.Helper()
	if n, rev := r.CountOf(user); n != counted || rev != revision {
		t.Fatalf("数える登録が違う: got %d(順 %d), want %d(順 %d)", n, rev, counted, revision)
	}
}

// PRES-01、PRES-02: 段階ごとの、数えることと、届ける先にすること。登録しただけでは、数えず、切れた登録は、除くまで、数える。
// 順を示す値は、登録を変えるたびに、1つ進み、数を引いても、進まない。
func TestStages(t *testing.T) {
	r := New()
	sink := &fakeSink{}
	deliver := func(want int) {
		t.Helper()
		r.Deliver([]domain.UserID{alice}, message(1))
		if got := sink.count(); got != want {
			t.Fatalf("受け取った数が違う: got %d, want %d", got, want)
		}
	}
	wantCountOf(t, r, alice, 0, 0)

	id := r.Register(alice, aliceSession1, sink)
	wantCountOf(t, r, alice, 0, 1)
	deliver(1)

	shift, found := r.Establish(id)
	rev := wantShift(t, shift, found, 0, 1, 1)
	wantCountOf(t, r, alice, 1, rev)
	wantCountOf(t, r, bob, 0, rev)
	deliver(2)

	shift, found = r.Disconnect(id)
	rev = wantShift(t, shift, found, 1, 1, rev)
	wantCountOf(t, r, alice, 1, rev)
	deliver(2)

	shift, found = r.Remove(id)
	rev = wantShift(t, shift, found, 1, 0, rev)
	wantCountOf(t, r, alice, 0, rev)
	deliver(2)
	if sink.terminated != 0 {
		t.Errorf("除いた口に、終わりを伝えた: %d回", sink.terminated)
	}
}

// PRES-01: 数は、利用者ごとに、ログイン状態に依らず、数える。順を示す値は、利用者に依らず、1つの連番である。
func TestCountsPerUser(t *testing.T) {
	r := New()
	first := r.Register(alice, aliceSession1, &fakeSink{})
	second := r.Register(alice, aliceSession2, &fakeSink{})
	other := r.Register(bob, bobSession, &fakeSink{})

	shift, found := r.Establish(first)
	rev := wantShift(t, shift, found, 0, 1, 3)
	shift, found = r.Establish(other)
	rev = wantShift(t, shift, found, 0, 1, rev)
	shift, found = r.Establish(second)
	rev = wantShift(t, shift, found, 1, 2, rev)
	shift, found = r.Remove(first)
	rev = wantShift(t, shift, found, 2, 1, rev)
	wantCountOf(t, r, alice, 1, rev)
	wantCountOf(t, r, bob, 1, rev)
}

// 成り立っていない登録は、除いても、数が変わらない。
func TestRemoveBeforeEstablished(t *testing.T) {
	r := New()
	id := r.Register(alice, aliceSession1, &fakeSink{})
	shift, found := r.Remove(id)
	wantShift(t, shift, found, 0, 0, 1)
}

// 当たる段階の登録がない場合は、何も変えず、順を示す値も、進めない。
func TestOperationsWithoutMatchingStage(t *testing.T) {
	r := New()
	registeredOnly := r.Register(alice, aliceSession1, &fakeSink{})
	open := r.Register(alice, aliceSession1, &fakeSink{})
	r.Establish(open)
	lost := r.Register(alice, aliceSession1, &fakeSink{})
	r.Establish(lost)
	r.Disconnect(lost)
	gone := r.Register(bob, bobSession, &fakeSink{})
	r.Establish(gone)
	r.Terminate(bobSession)
	counted, rev := r.CountOf(alice)

	for name, call := range map[string]func() (outport.PresenceShift, bool){
		"登録しただけの登録を、切る":     func() (outport.PresenceShift, bool) { return r.Disconnect(registeredOnly) },
		"成り立った登録を、もう1度、進める": func() (outport.PresenceShift, bool) { return r.Establish(open) },
		"切れた登録を、成り立たせる":     func() (outport.PresenceShift, bool) { return r.Establish(lost) },
		"切れた登録を、もう1度、切る":    func() (outport.PresenceShift, bool) { return r.Disconnect(lost) },
		"終わらせた登録を、成り立たせる":   func() (outport.PresenceShift, bool) { return r.Establish(gone) },
		"終わらせた登録を、切る":       func() (outport.PresenceShift, bool) { return r.Disconnect(gone) },
		"終わらせた登録を、除く":       func() (outport.PresenceShift, bool) { return r.Remove(gone) },
	} {
		if _, found := call(); found {
			t.Errorf("%s: 当たる登録が、あることになっている", name)
		}
	}
	if shift := r.Terminate(carolSession); shift.Before != shift.After || shift.Revision != rev {
		t.Errorf("当たる登録のない、終わらせる操作の結果が違う: %+v", shift)
	}
	wantCountOf(t, r, alice, counted, rev)
	wantCountOf(t, r, bob, 0, rev)
}

// AUTH-26、PRES-01: 終わらせる操作は、どの段階の登録も除き、数えなくする。終わりを伝えるのは、届ける先であった口だけである。
func TestTerminateAllStages(t *testing.T) {
	r := New()
	sinks := map[string]*fakeSink{"登録した": {}, "成り立った": {}, "切れた": {}, "別の端末": {}}
	r.Register(alice, aliceSession1, sinks["登録した"])
	r.Establish(r.Register(alice, aliceSession1, sinks["成り立った"]))
	lost := r.Register(alice, aliceSession1, sinks["切れた"])
	r.Establish(lost)
	r.Disconnect(lost)
	r.Establish(r.Register(alice, aliceSession2, sinks["別の端末"]))
	_, rev := r.CountOf(alice)

	rev = wantShift(t, r.Terminate(aliceSession1), true, 3, 1, rev)
	for name, want := range map[string]int{"登録した": 1, "成り立った": 1, "切れた": 0, "別の端末": 0} {
		if got := sinks[name].terminated; got != want {
			t.Errorf("%s に、終わりを伝えた回数が違う: got %d, want %d", name, got, want)
		}
	}
	wantShift(t, r.Terminate(aliceSession2), true, 1, 0, rev)
}

// PRES-04: 同時の操作の間でも、数が、0 と、1以上の間を移ることは、ちょうど1つの操作の結果に現れる。
// 数を変えた結果を、順を示す値の順に並べると、前の結果の、後の数から、途切れずに続く。同時に引いた値は、先に返った値より、小さくない。
func TestConcurrentShifts(t *testing.T) {
	r := New()
	const workers, rounds = 8, 100
	var (
		mu     sync.Mutex
		shifts []outport.PresenceShift
		wg     sync.WaitGroup
	)
	note := func(shift outport.PresenceShift) {
		if shift.Before != shift.After {
			mu.Lock()
			shifts = append(shifts, shift)
			mu.Unlock()
		}
		if _, rev := r.CountOf(alice); rev < shift.Revision {
			t.Errorf("後に引いた値が、小さい: got %d, 先の値 %d", rev, shift.Revision)
		}
	}
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			session := domain.RestoreSessionID(string(rune('a' + i/2))) // 2つの処理が、1つのログイン状態を使う。
			for j := range rounds {
				id := r.Register(alice, session, &fakeSink{})
				shift, _ := r.Establish(id)
				note(shift)
				if j%3 == 0 {
					note(r.Terminate(session))
				}
				shift, _ = r.Disconnect(id)
				note(shift)
				shift, _ = r.Remove(id)
				note(shift)
			}
		}()
	}
	wg.Wait()

	wantCount := 0
	slices.SortStableFunc(shifts, func(a, b outport.PresenceShift) int { return cmp.Compare(a.Revision, b.Revision) })
	for _, shift := range shifts {
		if shift.Before != wantCount {
			t.Fatalf("前の結果から、続いていない: %+v、前の結果の、後の数 %d", shift, wantCount)
		}
		wantCount = shift.After
	}
	if n, _ := r.CountOf(alice); n != 0 || wantCount != 0 {
		t.Errorf("すべて除いた後の数が違う: %d(最後の結果 %d)", n, wantCount)
	}
}
