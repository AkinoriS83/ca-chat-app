package wsdelivery

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// onlineOf は、判定した状態を、Lookup で読む。
func onlineOf(t *testing.T, hub *Hub, u domain.User) bool {
	t.Helper()
	got := hub.Lookup(context.Background(), []domain.User{u})
	if len(got) != 1 || got[0].User.ID != u.ID {
		t.Fatalf("Lookup の結果が違う: %+v", got)
	}
	return got[0].Online
}

// requireExpire は、Expire が返す、届け終えていない利用者を確かめる。
func requireExpire(t *testing.T, hub *Hub, now time.Time, want ...domain.User) {
	t.Helper()
	got := hub.Expire(context.Background(), now)
	ids := []domain.UserID{}
	for _, u := range want {
		ids = append(ids, u.ID)
	}
	slices.Sort(ids)
	if !slices.Equal(got, ids) {
		t.Fatalf("届け終えていない利用者が違う: %v, want %v", got, ids)
	}
}

// presenceSent は、書き込み口に届いた、プレゼンスの配信を、厳密に復号して返す(PS-13)。
func presenceSent(t *testing.T, s *recordingSink) []openapi.Presence {
	t.Helper()
	var out []openapi.Presence
	for _, data := range s.sent {
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(data, &head); err != nil {
			t.Fatal(err)
		}
		if head.Type != "presence" {
			continue
		}
		var ev map[string]json.RawMessage
		if err := json.Unmarshal(data, &ev); err != nil {
			t.Fatal(err)
		}
		if len(ev) != 2 {
			t.Fatalf("プレゼンスの配信が、定めない項目を持つ: %s", data)
		}
		var p map[string]any
		if err := json.Unmarshal(ev["presence"], &p); err != nil {
			t.Fatal(err)
		}
		if len(p) != 2 {
			t.Fatalf("プレゼンスが、識別名と、オンラインかどうかのほかの項目を持つ: %s", data)
		}
		var presence openapi.Presence
		if err := json.Unmarshal(ev["presence"], &presence); err != nil {
			t.Fatal(err)
		}
		out = append(out, presence)
	}
	return out
}

// PS-01、ADR-039: 最初の接続の登録で、待たずに、オンラインになる。2つ目の接続では、変わらない。
func TestRegister_ComesOnlineOnFirstConnection(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()

	if onlineOf(t, hub, bob) {
		t.Fatal("接続の前に、オンラインである")
	}
	if !hub.Register(ctx, sessionOf(bob), newRecordingSink()) {
		t.Fatal("最初の接続で、オンラインにならない")
	}
	if hub.Register(ctx, sessionOf(bob), newRecordingSink()) {
		t.Fatal("2つ目の接続で、オンラインになったと返した")
	}
	if !onlineOf(t, hub, bob) || onlineOf(t, hub, alice) {
		t.Fatal("判定した状態が違う")
	}
	// 変わった利用者は、届け終えていない利用者に入る。
	requireExpire(t, hub, testNow, bob)
	hub.Announce(ctx, testNow, bob.ID, nil)
	requireExpire(t, hub, testNow)
}

// PS-03: 接続の終わりから、猶予の直前までは、オンライン。猶予ちょうどで、オフライン。
// 猶予は、最後の接続の終わりから数える。2つの接続の一方を閉じても、オンラインのままである。
func TestUnregister_GraceFromLastEnd(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	tab1, tab2 := newRecordingSink(), newRecordingSink()
	hub.Register(ctx, sessionOf(bob), tab1)
	hub.Register(ctx, sessionOf(bob), tab2)
	hub.Announce(ctx, testNow, bob.ID, nil)

	hub.Unregister(ctx, tab1, testNow)
	requireExpire(t, hub, testNow.Add(2*domain.PresenceGrace))
	if !onlineOf(t, hub, bob) {
		t.Fatal("一方を閉じた後に、オフラインになった")
	}

	last := testNow.Add(10 * time.Second)
	hub.Unregister(ctx, tab2, last)
	if !onlineOf(t, hub, bob) {
		t.Fatal("接続の終わりで、判定した状態が変わった")
	}
	// 前の接続の終わりからの猶予では、数え続ける。
	requireExpire(t, hub, testNow.Add(domain.PresenceGrace))
	requireExpire(t, hub, last.Add(domain.PresenceGrace-time.Microsecond))
	if !onlineOf(t, hub, bob) {
		t.Fatal("猶予の直前に、オフラインになった")
	}
	requireExpire(t, hub, last.Add(domain.PresenceGrace), bob)
	if onlineOf(t, hub, bob) {
		t.Fatal("猶予ちょうどに、オフラインにならない")
	}
	// 届けるまで、届け終えていない利用者に残る。
	requireExpire(t, hub, last.Add(domain.PresenceGrace+time.Second), bob)
}

// PS-03: 猶予の間に、接続し直すと(同じ端末でなくてよい)、変化としない。猶予を過ぎても、オンラインのままである。
func TestRegister_DuringGraceIsNotAChange(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	tab := newRecordingSink()
	hub.Register(ctx, sessionOf(bob), tab)
	hub.Announce(ctx, testNow, bob.ID, nil)
	hub.Unregister(ctx, tab, testNow)

	if hub.Register(ctx, sessionOf(bob), newRecordingSink()) {
		t.Fatal("猶予の間の接続で、オンラインになったと返した")
	}
	requireExpire(t, hub, testNow.Add(domain.PresenceGrace))
	if !onlineOf(t, hub, bob) {
		t.Fatal("保たれている接続があるのに、オフラインになった")
	}
}

// PS-05、ADR-039: 登録の取り消しは、猶予に入れずに、待たずに、オフラインにする。
func TestCancel_GoesOfflineWithoutGrace(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	s := newRecordingSink()
	hub.Register(ctx, sessionOf(bob), s)
	hub.Announce(ctx, testNow, bob.ID, nil)

	hub.Cancel(ctx, s)
	if onlineOf(t, hub, bob) {
		t.Fatal("取り消しの後も、オンラインである")
	}
	requireExpire(t, hub, testNow, bob)
	// 取り消した接続の、接続の終わりは、何もしない。
	hub.Unregister(ctx, s, testNow)
	hub.Announce(ctx, testNow, bob.ID, nil)
	requireExpire(t, hub, testNow)
	if onlineOf(t, hub, bob) {
		t.Fatal("取り消した接続が、猶予に入った")
	}
}

// PS-02、PS-05: ログイン状態を無効にすると、保たれている接続も、猶予の間にある接続も、数えなくなり、
// 待たずに、オフラインになる。別のログイン状態による接続があれば、オンラインのままである。
func TestCloseBySession_StopsCountingIncludingGrace(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	first := sessionOf(bob)
	second := domain.Session{ID: "another-session-of-bob", UserID: bob.ID, ExpiresAt: testNow.Add(time.Hour)}

	// 猶予の間にある接続だけを持つ。
	tab := newRecordingSink()
	hub.Register(ctx, first, tab)
	hub.Unregister(ctx, tab, testNow)
	hub.Announce(ctx, testNow, bob.ID, nil)
	if got := hub.CloseBySession(ctx, first.ID); !slices.Equal(got, []domain.UserID{bob.ID}) {
		t.Fatalf("オフラインになった利用者が違う: %v", got)
	}
	if onlineOf(t, hub, bob) {
		t.Fatal("猶予の間にある接続を、数え続けている")
	}

	// 別のブラウザの接続がある。
	hub.Register(ctx, first, newRecordingSink())
	hub.Register(ctx, second, newRecordingSink())
	if got := hub.CloseBySession(ctx, first.ID); len(got) != 0 {
		t.Fatalf("別のログイン状態による接続があるのに、オフラインになった: %v", got)
	}
	if !onlineOf(t, hub, bob) {
		t.Fatal("オンラインでない")
	}
	if got := hub.CloseBySession(ctx, "unknown-session"); len(got) != 0 {
		t.Fatalf("知らないログイン状態で、利用者を返した: %v", got)
	}
}

// PS-05、ADR-039: 保たれている接続の、ログイン状態の期限による変化は、片付けが閉じた後、次の Expire が渡す。
// 猶予の間にある接続は、ログイン状態の期限で、Expire が除く。
func TestExpiry_OfConnectionsStopsCounting(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	expiresAt := testNow.Add(time.Hour)

	held := newRecordingSink()
	hub.Register(ctx, domain.Session{ID: "held", UserID: bob.ID, ExpiresAt: expiresAt}, held)
	hub.Announce(ctx, testNow, bob.ID, nil)
	hub.CloseExpired(ctx, expiresAt)
	if held.ended != 1 || onlineOf(t, hub, bob) {
		t.Fatal("期限を過ぎた接続を、閉じて、数えなくしていない")
	}
	requireExpire(t, hub, expiresAt, bob)
	hub.Announce(ctx, expiresAt, bob.ID, nil)

	// 猶予の間にある接続の、期限。
	tab := newRecordingSink()
	hub.Register(ctx, domain.Session{ID: "grace", UserID: carol.ID, ExpiresAt: expiresAt}, tab)
	hub.Announce(ctx, testNow, carol.ID, nil)
	hub.Unregister(ctx, tab, expiresAt.Add(-time.Second))
	requireExpire(t, hub, expiresAt.Add(-time.Microsecond))
	if !onlineOf(t, hub, carol) {
		t.Fatal("期限の直前に、オフラインになった")
	}
	requireExpire(t, hub, expiresAt, carol)
	if onlineOf(t, hub, carol) {
		t.Fatal("期限に、オフラインにならない")
	}
}

// RL-18、ADR-039: 配信の中で、期限を過ぎたログイン状態による接続を閉じると、数えなくなる。猶予には、入れない。
func TestDeliver_ExpiredConnectionStopsCounting(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	expiresAt := testNow.Add(time.Hour)
	s := newRecordingSink()
	hub.Register(ctx, domain.Session{ID: "expiring", UserID: bob.ID, ExpiresAt: expiresAt}, s)
	hub.Announce(ctx, testNow, bob.ID, nil)

	hub.Deliver(ctx, expiresAt, []domain.User{alice, bob}, testMessage(alice, "hello"))
	if onlineOf(t, hub, bob) {
		t.Fatal("閉じた接続を、数え続けている")
	}
	requireExpire(t, hub, expiresAt, bob)
}

// ADR-039: 接続と切断を繰り返しても、猶予の間にある接続は、ログイン状態の数を超えない。
func TestUnregister_KeepsOneEndPerSession(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	for i := range 100 {
		s := newRecordingSink()
		hub.Register(ctx, sessionOf(bob), s)
		hub.Unregister(ctx, s, testNow.Add(time.Duration(i)*time.Millisecond))
	}
	hub.mu.Lock()
	n := len(hub.ended)
	at := hub.ended[sessionOf(bob).ID].at
	hub.mu.Unlock()
	if n != 1 || !at.Equal(testNow.Add(99*time.Millisecond)) {
		t.Fatalf("猶予の間にある接続が違う: %d, %v", n, at)
	}
	// 前の終わりより古い時刻は、最も新しい時刻を、戻さない。
	s := newRecordingSink()
	hub.Register(ctx, sessionOf(bob), s)
	hub.Unregister(ctx, s, testNow)
	hub.mu.Lock()
	at = hub.ended[sessionOf(bob).ID].at
	hub.mu.Unlock()
	if !at.Equal(testNow.Add(99 * time.Millisecond)) {
		t.Fatalf("終わった時刻が、戻った: %v", at)
	}
}

// PS-09、ADR-040: Announce は、列に加える時点の状態を運び、届け終えたものとする。宛先の接続にだけ届く。
// 宛先が空でも、届け終えたものとする。
func TestAnnounce_CarriesStateAtQueueTime(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	aliceTab, carolTab, bobTab := newRecordingSink(), newRecordingSink(), newRecordingSink()
	hub.Register(ctx, sessionOf(alice), aliceTab)
	hub.Register(ctx, sessionOf(carol), carolTab)
	hub.Register(ctx, sessionOf(bob), bobTab)
	// bob がオンラインになった後、届ける前に、オフラインに戻った。
	hub.Cancel(ctx, bobTab)

	hub.Announce(ctx, testNow, bob.ID, []domain.DirectPeer{{Conversation: convAB, User: alice}})

	if got := presenceSent(t, aliceTab); !slices.Equal(got, []openapi.Presence{{ConversationId: string(convAB), Online: false}}) {
		t.Fatalf("届いたプレゼンスが違う: %+v", got)
	}
	if got := presenceSent(t, carolTab); len(got) != 0 {
		t.Fatalf("宛先でない利用者に届いた: %+v", got)
	}
	requireExpire(t, hub, testNow, alice, carol)
}

// AC-6、RL-18: Announce と Introduce は、期限を過ぎたログイン状態による接続に、届けずに、閉じる。
// 列に加えられなかった接続は、閉じる。
func TestPresenceDelivery_ExpiredAndFullConnections(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	expiresAt := testNow.Add(time.Hour)
	expiring, full, healthy := newRecordingSink(), newRecordingSink(), newRecordingSink()
	full.accept = false
	hub.Register(ctx, domain.Session{ID: "expiring", UserID: alice.ID, ExpiresAt: expiresAt}, expiring)
	valid := domain.Session{ID: "valid", UserID: alice.ID, ExpiresAt: expiresAt.Add(time.Hour)}
	hub.Register(ctx, valid, full)
	hub.Register(ctx, valid, healthy)
	hub.Register(ctx, sessionOf(bob), newRecordingSink())

	hub.Announce(ctx, expiresAt, bob.ID, []domain.DirectPeer{{Conversation: convAB, User: alice}})
	if len(expiring.sent) != 0 || expiring.ended != 1 {
		t.Fatal("期限を過ぎた接続に、届けたか、閉じていない")
	}
	if full.closed != 1 {
		t.Fatal("加えられなかった接続を、閉じていない")
	}
	if len(presenceSent(t, healthy)) != 1 {
		t.Fatal("有効な接続に、届いていない")
	}
}

// PS-08、ADR-040: 成立のときの配信は、双方に、相手の状態を届ける。届け終えたものとは、しない。
func TestIntroduce_SendsEachOthersState(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	aliceTab, carolTab, bobTab := newRecordingSink(), newRecordingSink(), newRecordingSink()
	hub.Register(ctx, sessionOf(alice), aliceTab)
	hub.Register(ctx, sessionOf(carol), carolTab)
	hub.Register(ctx, sessionOf(bob), bobTab)
	hub.Cancel(ctx, aliceTab) // alice は、オフラインになった

	hub.Introduce(ctx, testNow, convAC, carol.ID, alice.ID)

	if got := presenceSent(t, carolTab); !slices.Equal(got, []openapi.Presence{{ConversationId: string(convAC), Online: false}}) {
		t.Fatalf("carol に届いたプレゼンスが違う: %+v", got)
	}
	if got := presenceSent(t, bobTab); len(got) != 0 {
		t.Fatalf("参加者でない利用者に届いた: %+v", got)
	}
	requireExpire(t, hub, testNow, alice, bob, carol)

	aliceTab2 := newRecordingSink()
	hub.Register(ctx, sessionOf(alice), aliceTab2)
	hub.Introduce(ctx, testNow, convAC, carol.ID, alice.ID)
	if got := presenceSent(t, aliceTab2); !slices.Equal(got, []openapi.Presence{{ConversationId: string(convAC), Online: true}}) {
		t.Fatalf("alice に届いたプレゼンスが違う: %+v", got)
	}
}

// PS-13、ADR-048: プレゼンスの配信は、種類と、会話の識別子と、オンラインかどうかだけを持つ。
func TestAnnounce_EncodesPresenceEvent(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	s := newRecordingSink()
	hub.Register(ctx, sessionOf(alice), s)
	hub.Register(ctx, sessionOf(bob), newRecordingSink())

	hub.Announce(ctx, testNow, bob.ID, []domain.DirectPeer{{Conversation: convAB, User: alice}})

	if len(s.sent) != 1 || string(s.sent[0]) != `{"presence":{"conversationId":"c0000000-0000-4000-8000-000000000001","online":true},"type":"presence"}` {
		t.Fatalf("プレゼンスの配信が違う: %q", s.sent)
	}
}

// PF-12、PF-13、ADR-049: プロフィールの配信は、本人の接続には、会話の識別子を添えずに、会話を共有する相手の
// 接続には、その相手との会話の識別子を添えて届ける。宛先でない利用者には、届かない。
func TestDeliverProfile_SendsToSubjectAndPeers(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	aliceTab1, aliceTab2, bobTab, carolTab := newRecordingSink(), newRecordingSink(), newRecordingSink(), newRecordingSink()
	hub.Register(ctx, sessionOf(alice), aliceTab1)
	hub.Register(ctx, sessionOf(alice), aliceTab2)
	hub.Register(ctx, sessionOf(bob), bobTab)
	hub.Register(ctx, sessionOf(carol), carolTab)
	saved := alice
	saved.DisplayName = domain.RestoreDisplayName("Alice <b>")
	saved.ProfileRevision = 2

	hub.DeliverProfile(ctx, testNow, saved, []domain.DirectPeer{{Conversation: convAB, User: bob}})

	own := `{"profile":{"displayName":"Alice \u003cb\u003e","handle":"alice","revision":2},"type":"profile"}`
	for _, s := range []*recordingSink{aliceTab1, aliceTab2} {
		if len(s.sent) != 1 || string(s.sent[0]) != own {
			t.Fatalf("本人に届いた配信が違う: %q", s.sent)
		}
	}
	peer := `{"conversationId":"` + string(convAB) + `","profile":{"displayName":"Alice \u003cb\u003e","handle":"alice","revision":2},"type":"profile"}`
	if len(bobTab.sent) != 1 || string(bobTab.sent[0]) != peer {
		t.Fatalf("相手に届いた配信が違う: %q", bobTab.sent)
	}
	if len(carolTab.sent) != 0 {
		t.Fatalf("宛先でない利用者に届いた: %q", carolTab.sent)
	}
}

// AC-6、RL-18: プロフィールの配信は、期限を過ぎたログイン状態による接続に、届けずに、閉じる。
// 列に加えられなかった接続は、閉じる。
func TestDeliverProfile_ExpiredAndFullConnections(t *testing.T) {
	hub := newTestHub()
	ctx := context.Background()
	expiresAt := testNow.Add(time.Hour)
	expiring, full, healthy := newRecordingSink(), newRecordingSink(), newRecordingSink()
	full.accept = false
	hub.Register(ctx, domain.Session{ID: "expiring", UserID: bob.ID, ExpiresAt: expiresAt}, expiring)
	valid := domain.Session{ID: "valid", UserID: bob.ID, ExpiresAt: expiresAt.Add(time.Hour)}
	hub.Register(ctx, valid, full)
	hub.Register(ctx, valid, healthy)

	hub.DeliverProfile(ctx, expiresAt, alice, []domain.DirectPeer{{Conversation: convAB, User: bob}})

	if len(expiring.sent) != 0 || expiring.ended != 1 {
		t.Fatal("期限を過ぎた接続に、届けたか、閉じていない")
	}
	if full.closed != 1 {
		t.Fatal("加えられなかった接続を、閉じていない")
	}
	if len(healthy.sent) != 1 {
		t.Fatal("有効な接続に、届いていない")
	}
}
