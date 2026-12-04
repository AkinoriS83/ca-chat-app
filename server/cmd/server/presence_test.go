package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/eventlog"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/schedule"
	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/wsaccept"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 「プレゼンス」の仕様の受け入れ基準を、サーバーへ直接に送った要求と接続で確かめる。
// alice と bob の間には、成立した会話があり、carol は、どちらとも会話を共有しない(仕様「受け入れ基準」)。
// プレゼンスが届かないことは、番兵のメッセージで確かめる(requireNextIncludingPresence)。

// presenceServer は、alice と bob の間の会話を、成立させたサーバーを返す。
func presenceServer(t *testing.T, opts ...serverOption) *testServer {
	t.Helper()
	s := startServer(t, opts...)
	s.mustSend("alice", "bob", "hello")
	return s
}

// requireLoggedOut は、ログアウトが完了することを確かめる。
func (s *testServer) requireLoggedOut(b *browser) {
	s.t.Helper()
	if resp := s.logout(b); resp.Status != http.StatusNoContent {
		s.t.Fatalf("ログアウトが完了しない: %d %s", resp.Status, resp.Body)
	}
}

// PS-01: bob の接続を、サーバーが受け付けると、alice の端末に、操作なしに、オンラインが届く。ログインと、HTTP の操作
// だけでは、届かない。2つ目の接続では、届かない。後から接続した端末の知らせは、オンラインを含む。
func TestPresence_ConnectionBringsOnline(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	alice.requireReady(map[string]bool{"bob": false})

	// ログインと、HTTP の操作だけでは、オンラインにならない(bob は、presenceServer の送信で、ログインしている)。
	s.findUser(s.as("bob"), "alice")
	s.historyFrom(s.as("bob"), "alice")
	alice.requireNextIncludingPresence(s.mustSend("bob", "alice", "via http"))

	bob1 := s.connect("bob")
	alice.requirePresence("bob", true)
	bob1.requireReady(map[string]bool{"alice": true})

	s.connect("bob")
	alice.requireNextIncludingPresence(s.mustSend("bob", "alice", "second tab"))

	s.connect("alice").requireReady(map[string]bool{"bob": true})
}

// PS-02: ログアウトで、ほかに数える接続がなければ、猶予を確かめる操作を待たずに、オフラインが届く。
// 別のブラウザの接続があれば、オンラインのままであり、何も届かない。
func TestPresence_LogoutBringsOfflineWithoutWaiting(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	s.connect("bob")
	alice.requirePresence("bob", true)

	other := s.newBrowser("bob")
	s.connectAs(other)
	s.requireLoggedOut(s.as("bob"))
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "still online"))

	s.requireLoggedOut(other)
	alice.requirePresence("bob", false)
}

// PS-03、PS-04、DD-25: 端末をすべて閉じると、最後の接続の終わりから、猶予の直前までは、オンラインのままであり、
// 猶予ちょうどの、猶予を確かめる操作で、オフラインが届く。2つの端末の一方を閉じても、変わらない。猶予の間の
// 接続し直し(別の端末)では、何も届かない。猶予を超えた後の再接続では、オフライン、オンラインの順に届く。
func TestPresence_Grace(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	tab1 := s.connect("bob")
	tab2 := s.connect("bob")
	alice.requirePresence("bob", true)

	s.closeAndWait(tab1)
	s.clock.advance(2 * domain.PresenceGrace)
	s.mustCheckPresence()
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "one tab left"))

	// 猶予の間の、接続し直し。
	s.closeAndWait(tab2)
	s.clock.advance(domain.PresenceGrace / 2)
	s.mustCheckPresence()
	reopened := s.connectAs(s.newBrowser("bob"))
	s.clock.advance(domain.PresenceGrace)
	s.mustCheckPresence()
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "reopened"))

	// 最後の接続の終わりから、猶予を数える。
	s.closeAndWait(reopened)
	s.clock.advance(domain.PresenceGrace - time.Microsecond)
	s.mustCheckPresence()
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "just before"))
	s.clock.advance(time.Microsecond)
	s.mustCheckPresence()
	alice.requirePresence("bob", false)
	// 届け終えた変化は、次の回に、届かない。
	s.mustCheckPresence()

	s.connect("bob")
	alice.requirePresence("bob", true)
}

// PS-04、DD-12: pong を返さない接続(テストの側が、読み取りを止める)を、サーバーは、間隔と、待つ時間のうちに閉じ、
// 猶予に入れる。読み取りを続ける接続は、間隔を超えて保たれ、その間の配信が届く。
func TestPresence_DetectsSilentConnection(t *testing.T) {
	// pong を待つ時間は、間隔より長くする。読み取りを続ける接続が、端末(テストを実行する環境)の遅れで、
	// pong を返しそびれて、閉じられないためである。検知までの時間は、2つの和であり、1秒に満たない。
	const ping, wait = 30 * time.Millisecond, 300 * time.Millisecond
	s := presenceServer(t, withPing(ping, wait), withKeepalive(10*time.Millisecond))

	before := s.registry.ends.Load()
	silent := s.connect("bob")
	// 読み取りを止める。pong は、読み取りの中で返されるため、返らない。
	s.waitConnectionEnd(before)
	ctx, cancel := context.WithTimeout(context.Background(), eventTimeout)
	defer cancel()
	for {
		if _, _, err := silent.conn.Read(ctx); err != nil {
			break
		}
	}
	if !strings.Contains(s.logs.String(), `"reason":"pong_timeout"`) {
		t.Fatal("pong が返らないことで、閉じたことが、記録されていない")
	}

	// 猶予に入っている(オンラインのまま)。
	watcher := s.connect("alice")
	watcher.requireReady(map[string]bool{"bob": true})
	watcher.close()
	s.clock.advance(domain.PresenceGrace)
	s.mustCheckPresence()
	s.connect("alice").requireReady(map[string]bool{"bob": false})

	// 読み取りを続ける接続は、間隔を超えて(ping の10回分の間)保たれる。
	reading := s.connect("carol")
	until := time.Now().Add(10 * ping)
	for time.Now().Before(until) {
		if ev := reading.nextIncludingKeepalive(); ev.Type != "keepalive" {
			t.Fatalf("定期の知らせではない: %s", ev.Raw)
		}
	}
	sent := s.mustSend("alice", "carol", "still connected")
	reading.requireNext(sent)
}

// PS-04、DD-13: 途絶えた接続を検知するまでの最長の時間と、猶予を確かめる間隔の和は、30秒以内である。
func TestPresence_DetectionAndCheckWithinLimit(t *testing.T) {
	if got := wsaccept.PingInterval + wsaccept.PongWait + schedule.PresenceInterval; got > 30*time.Second {
		t.Fatalf("検知と、猶予を確かめる間隔の和が、30秒を超える: %v", got)
	}
}

// PS-05: 猶予の間にある接続だけを持つ bob が、ログアウトすると、猶予を待たずに、オフラインが届く。
func TestPresence_LogoutDuringGrace(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	s.closeAndWait(s.connect("bob"))
	alice.requirePresence("bob", true)

	s.requireLoggedOut(s.as("bob"))
	alice.requirePresence("bob", false)
}

// PS-05: 同じブラウザでのログインし直しで、前のログイン状態による接続は、数えられなくなる。
func TestPresence_LoginAgainInSameBrowser(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	b := s.as("bob")
	tab := s.connectAs(b)
	alice.requirePresence("bob", true)

	a := presetAccounts["bob"]
	s.mustLoginIn(a.Contact, a.Secret, b.Cookie)
	tab.requireSessionEnded()
	alice.requirePresence("bob", false)
}

// PS-05、DD-06: 保たれている接続の、ログイン状態の期限では、片付けが閉じた後の、猶予を確かめる操作で、
// オフラインが届く。猶予の間にある接続の期限では、猶予を確かめる操作で届く。
func TestPresence_SessionExpiry(t *testing.T) {
	for _, inGrace := range []bool{false, true} {
		name := "保たれている接続"
		if inGrace {
			name = "猶予の間にある接続"
		}
		t.Run(name, func(t *testing.T) {
			s := startServer(t)
			bobBrowser := s.as("bob") // bob のログイン状態は、alice より先に、期限になる
			s.clock.advance(time.Hour)
			s.mustSend("alice", "bob", "hello")
			alice := s.connect("alice")
			tab := s.connectAs(bobBrowser)
			alice.requirePresence("bob", true)
			if inGrace {
				s.clock.advance(domain.SessionLifetime - time.Hour - time.Second)
				s.closeAndWait(tab)
				s.clock.advance(time.Second)
			} else {
				s.clock.advance(domain.SessionLifetime - time.Hour)
				s.sweep()
				tab.requireSessionEnded()
				// 片付けの中では、届かない(DD-06)。
				alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "after sweep"))
			}
			s.mustCheckPresence()
			alice.requirePresence("bob", false)
		})
	}
}

// PS-06: サーバーが再起動すると、すべての利用者は、オフラインから始まり、再接続によって、オンラインが届く。
// 再起動の前の猶予は、引き継がれない。
func TestPresence_Restart(t *testing.T) {
	s := presenceServer(t)
	s.connect("alice")
	s.closeAndWait(s.connect("bob")) // 再起動の前に、猶予に入った

	restarted := s.restart()
	alice := restarted.connectAs(s.as("alice"))
	alice.requireReady(map[string]bool{"bob": false})
	restarted.connectAs(s.as("bob"))
	alice.requirePresence("bob", true)
}

// PS-07: 知らせは、一覧の1回分を超える相手を、すべて含む。利用者自身は、含まない。
func TestPresence_ReadyIncludesEveryPeer(t *testing.T) {
	s := startServer(t)
	want := map[string]bool{}
	for _, handle := range s.mustSeedPeers("peer", domain.ConversationListPageSize+5) {
		s.mustSend("alice", handle, "hello")
		want[handle] = false
	}
	s.mustSend("bob", "alice", "hello")
	s.connect("bob")
	want["bob"] = true

	s.connect("alice").requireReady(want)
}

// PS-08: 相手を特定し、履歴を取得しただけでは、どちらの知らせにも、配信にも、現れない。最初のメッセージで、
// 双方に、相手のプレゼンスが届く。2通目と、保管済みのメッセージの送り直しでは、届かない。以後の変化が届く。
func TestPresence_EstablishmentIntroduces(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	carol := s.connect("carol")
	carol.requireReady(map[string]bool{})

	s.findUser(s.as("carol"), "alice")
	s.historyFrom(s.as("carol"), "alice")
	s.connect("carol").requireReady(map[string]bool{})
	s.connect("alice").requireReady(map[string]bool{"bob": false})

	sendID := newSendID(t)
	first := s.mustSendWithID("carol", "alice", sendID, "first")
	carol.requireNextIncludingPresence(first)
	carol.requirePresence("alice", true)
	alice.requireNextIncludingPresence(first)
	alice.requirePresence("carol", true)

	s.mustSendWithID("carol", "alice", sendID, "first") // 送り直し(配信しない)
	second := s.mustSend("alice", "carol", "second")
	carol.requireNextIncludingPresence(second)
	alice.requireNextIncludingPresence(second)
	sentinel := s.mustSend("alice", "carol", "sentinel")
	carol.requireNextIncludingPresence(sentinel)

	s.requireLoggedOut(s.as("carol"))
	alice.requireNextIncludingPresence(sentinel)
	alice.requirePresence("carol", false)
}

// PS-09: 成立の前に、相手がオフラインになっていた場合、成立のときの配信は、オフラインを運ぶ。
func TestPresence_EstablishmentWithOfflinePeer(t *testing.T) {
	s := presenceServer(t)
	s.closeAndWait(s.connect("alice"))
	s.requireLoggedOut(s.as("alice"))
	carol := s.connect("carol")

	first := s.mustSend("carol", "alice", "first")
	carol.requireNextIncludingPresence(first)
	carol.requirePresence("alice", false)
}

// failingPeers は、ListDirectPeers を、失敗させられる、保管先を読むポートである(PS-09)。
type failingPeers struct {
	port.ConversationReader
	fail *atomic.Bool
}

var errPeersUnavailable = errors.New("peers unavailable")

func (r failingPeers) ListDirectPeers(ctx context.Context, user domain.UserID) ([]domain.User, error) {
	if r.fail.Load() {
		return nil, errPeersUnavailable
	}
	return r.ConversationReader.ListDirectPeers(ctx, user)
}

// PS-09、DD-16: 宛先を読めずに、届けられなかった変化は、ログアウトを完了させ、変化を届ける手順の名前で記録され、
// 猶予を確かめる操作で、やり直される。接続を保っている alice の端末に、操作なしに届く。
func TestPresence_RetriesUndeliveredChange(t *testing.T) {
	fail := &atomic.Bool{}
	s := presenceServer(t, withReader(func(r port.ConversationReader) port.ConversationReader {
		return failingPeers{ConversationReader: r, fail: fail}
	}))
	alice := s.connect("alice")
	s.connect("bob")
	alice.requirePresence("bob", true)

	fail.Store(true)
	s.requireLoggedOut(s.as("bob"))
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "not yet"))
	failed := s.eventsOf("operation_failed")
	if len(failed) != 1 || failed[0]["operation"] != "announce presence" {
		t.Fatalf("変化を届ける手順の失敗の記録が違う: %v", failed)
	}
	if err := s.checkPresence(); err == nil {
		t.Fatal("宛先を読めないのに、猶予の確認が完了した")
	}

	fail.Store(false)
	s.mustCheckPresence()
	alice.requirePresence("bob", false)
}

// failingUserLookup は、FindByID を、失敗させられる、利用者を調べるポートである(PS-09)。
type failingUserLookup struct {
	port.UserDirectory
	fail *atomic.Bool
}

func (u failingUserLookup) FindByID(ctx context.Context, id domain.UserID) (domain.User, bool, error) {
	if u.fail.Load() {
		return domain.User{}, false, errPeersUnavailable
	}
	return u.UserDirectory.FindByID(ctx, id)
}

// PS-09: 届けられなかった変化の後、状態が戻った場合も、届くのは、列に加える時点の状態であり、最後に届いたものが、
// 最後の状態に合う。
func TestPresence_UndeliveredChangeThenRevert(t *testing.T) {
	fail := &atomic.Bool{}
	s := presenceServer(t, withUsers(func(u port.UserDirectory) port.UserDirectory {
		return failingUserLookup{UserDirectory: u, fail: fail}
	}))
	alice := s.connect("alice")
	s.connect("bob")
	alice.requirePresence("bob", true)

	fail.Store(true)
	s.requireLoggedOut(s.as("bob")) // オフラインは、届けられない
	s.connectAs(s.newBrowser("bob"))
	alice.requirePresence("bob", true)

	fail.Store(false)
	s.mustCheckPresence()
	alice.requireNextIncludingPresence(s.mustSend("alice", "bob", "settled"))
}

// PS-11: 会話を共有しない carol の端末には、alice と bob の変化も、変化があったことも、届かない。知らせは、空である。
// 期限を過ぎたログイン状態による接続には、届かない。
func TestPresence_NotVisibleToOthers(t *testing.T) {
	s := presenceServer(t)
	carol := s.connect("carol")
	carol.requireReady(map[string]bool{})
	alice := s.connect("alice")
	s.closeAndWait(s.connect("bob"))
	s.clock.advance(domain.PresenceGrace)
	s.mustCheckPresence()
	s.requireLoggedOut(s.as("alice"))
	alice.requireSessionEnded()

	peer := s.mustSeedPeers("dave", 1)[0]
	carol.requireNextIncludingPresence(s.mustSend("carol", peer, "sentinel"))
}

// PS-11、AC-6: 期限を過ぎたログイン状態による接続には、プレゼンスを届けずに、閉じる。
func TestPresence_NotDeliveredToExpiredSession(t *testing.T) {
	s := presenceServer(t)
	alice := s.connect("alice")
	s.clock.advance(domain.SessionLifetime)
	// bob の、新しいログイン状態による接続で、オンラインになり、届ける。alice の接続は、期限を過ぎている。
	s.connectAs(s.newBrowser("bob"))
	alice.requireSessionEnded()
}

// PS-15: プレゼンスの変化は、出来事として記録しない。
func TestPresence_ChangesAreNotRecorded(t *testing.T) {
	s := presenceServer(t)
	s.connect("alice")
	bob := s.as("bob") // ログインの記録は、数える前に済ませる
	count := func() int {
		n := 0
		for _, line := range s.logLines() {
			if line["msg"] == eventlog.Message {
				n++
			}
		}
		return n
	}
	before := count()

	tab := s.connectAs(bob)
	s.closeAndWait(tab)
	s.clock.advance(domain.PresenceGrace)
	s.mustCheckPresence()

	if got := count(); got != before {
		t.Fatalf("プレゼンスの変化で、出来事が記録された: %d → %d", before, got)
	}
}
