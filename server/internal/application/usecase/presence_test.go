package usecase

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// establish は、2人の間の会話を、最初のメッセージの送信で、成立させる。
func (w *world) establish(t *testing.T, from string, peer string) {
	t.Helper()
	if _, err := w.messageSender().Send(context.Background(), SendMessageInput{Actor: as(from), Source: source, Peer: peer, SendID: newTestSendID(len(w.store.messages)), Body: "hello"}); err != nil {
		t.Fatal(err)
	}
	w.log.calls = nil
	w.sessions.finds = 0
	w.presence.introduced = nil
}

// newTestSendID は、i ごとに異なる、送信の識別子を返す。
func newTestSendID(i int) string {
	hex := strconv.FormatInt(int64(i)+0xa00, 16)
	return "11111111-1111-4111-8111-" + strings.Repeat("0", 12-len(hex)) + hex
}

// handlesOf は、宛先の識別名を、昇順に返す。宛先が運ぶ会話の識別子が、その2人の会話のものであることも確かめる。
func (w *world) handlesOf(t *testing.T, subject domain.UserID, peers []domain.DirectPeer) []string {
	t.Helper()
	out := []string{}
	for _, p := range peers {
		if got := w.conversationOf(t, subject, p.User.ID); got != p.Conversation {
			t.Fatalf("宛先の会話の識別子が違う: %q, want %q", p.Conversation, got)
		}
		out = append(out, p.User.Handle.String())
	}
	slices.Sort(out)
	return out
}

// conversationOf は、2人の間の、成立した会話の識別子を返す。
func (w *world) conversationOf(t *testing.T, a, b domain.UserID) domain.ConversationID {
	t.Helper()
	pair, err := domain.NewDirectPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	conv, found, err := w.store.FindDirect(context.Background(), pair)
	if err != nil || !found {
		t.Fatalf("会話がない: %v", err)
	}
	return conv.ID
}

// PS-01、ADR-040、ADR-041: 接続によって、オンラインになった利用者は、確かめ直しの後に、会話を共有する利用者に届ける。
// 宛先の読み取りは、プレゼンスの一覧と、同じ1回である。出力は、会話を共有する利用者の、判定した状態である。
func TestAccept_AnnouncesAndReturnsPresences(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.establish(t, "carol", "alice")
	w.presence.online[bob.ID] = true
	ctx := context.Background()

	out, err := w.connectionKeeper().Accept(ctx, AcceptConnectionInput{Actor: as("alice"), Source: source, Connection: &fakeSink{}})
	if err != nil {
		t.Fatal(err)
	}

	calls := slices.DeleteFunc(slices.Clone(w.log.calls), func(c string) bool {
		return c != "registry.Register" && c != "presence.Announce" && c != "presence.Lookup"
	})
	if !slices.Equal(calls, []string{"registry.Register", "presence.Announce", "presence.Lookup"}) {
		t.Fatalf("呼んだ順が違う: %v", w.log.calls)
	}
	// 届けるのは、確かめ直し(2回目の確認)の後である。
	if w.sessions.finds != 2 {
		t.Fatalf("ログイン状態を確かめた回数が違う: %d", w.sessions.finds)
	}
	if len(w.store.peerReads) != 1 || w.store.peerReads[0] != alice.ID {
		t.Fatalf("会話を共有する利用者の読み取りが違う: %v", w.store.peerReads)
	}
	if len(w.presence.announced) != 1 {
		t.Fatalf("届けた回数が違う: %d", len(w.presence.announced))
	}
	a := w.presence.announced[0]
	if a.subject != alice.ID || !slices.Equal(w.handlesOf(t, alice.ID, a.recipients), []string{"bob", "carol"}) || !a.now.Equal(w.clock.now) {
		t.Fatalf("届けた内容が違う: %+v", a)
	}
	// ADR-048: プレゼンスは、接続した利用者と、その利用者の間の、会話の識別子で示す。
	withBob, withCarol := w.conversationOf(t, alice.ID, bob.ID), w.conversationOf(t, alice.ID, carol.ID)
	want := []PresenceView{{ConversationID: string(withBob), Online: true}, {ConversationID: string(withCarol), Online: false}}
	cmp := func(x, y PresenceView) int { return strings.Compare(x.ConversationID, y.ConversationID) }
	slices.SortFunc(out.Presences, cmp)
	slices.SortFunc(want, cmp)
	if !slices.Equal(out.Presences, want) {
		t.Fatalf("プレゼンスの一覧が違う: %+v", out.Presences)
	}
	// ADR-049: 本人のプロフィールは、確かめ直しが読んだ利用者である。
	if out.Self != (ProfileView{Handle: "alice", DisplayName: "Alice", Revision: 1}) {
		t.Fatalf("本人のプロフィールが違う: %+v", out.Self)
	}
}

// PS-01、PS-03: 2つ目の接続(オンラインのまま)では、届けない。会話を共有する利用者が居なければ、一覧は、空である。
func TestAccept_SecondConnectionDoesNotAnnounce(t *testing.T) {
	w := newWorld().loginAll()
	ctx := context.Background()
	keeper := w.connectionKeeper()
	if _, err := keeper.Accept(ctx, AcceptConnectionInput{Actor: as("bob"), Source: source, Connection: &fakeSink{}}); err != nil {
		t.Fatal(err)
	}
	w.presence.announced = nil

	out, err := keeper.Accept(ctx, AcceptConnectionInput{Actor: as("bob"), Source: source, Connection: &fakeSink{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.presence.announced) != 0 {
		t.Fatal("2つ目の接続で、届けた")
	}
	if out.Presences == nil || len(out.Presences) != 0 {
		t.Fatalf("プレゼンスの一覧が、空でない: %#v", out.Presences)
	}
}

// ADR-039、ADR-040: 会話を共有する利用者を読めなければ、登録を取り消して、受け付けない。届けない。
func TestAccept_PeersReadFailureCancels(t *testing.T) {
	w := newWorld().loginAll()
	w.store.peersErr = errBoom
	sink := &fakeSink{}

	_, err := w.connectionKeeper().Accept(context.Background(), AcceptConnectionInput{Actor: as("alice"), Source: source, Connection: sink})

	requireFailure(t, err)
	if len(w.registry.canceled) != 1 || len(w.registry.unregistered) != 0 || len(w.registry.registered) != 0 {
		t.Fatalf("登録を取り消していない: %v, %v", w.registry.canceled, w.registry.unregistered)
	}
	if len(w.presence.announced) != 0 {
		t.Fatal("届けた")
	}
}

// PS-05、ADR-039: 確かめ直しで拒否した接続は、登録を取り消す。宛先を読まず、届けない。
func TestAccept_RevokedSessionIsCanceledBeforeAnnouncing(t *testing.T) {
	w := newWorld().loginAll()
	w.sessions.afterFind = func() {
		delete(w.sessions.byCredential, as("alice").Credential)
	}

	_, err := w.connectionKeeper().Accept(context.Background(), AcceptConnectionInput{Actor: as("alice"), Source: source, Connection: &fakeSink{}})

	requireRejection(t, err, Unauthenticated)
	if len(w.registry.canceled) != 1 || len(w.store.peerReads) != 0 || len(w.presence.announced) != 0 {
		t.Fatalf("取り消し、読み取り、配信が違う: %v, %v, %v", w.registry.canceled, w.store.peerReads, w.presence.announced)
	}
}

// PS-02: ログアウトで、オフラインになった利用者の変化を、猶予を確かめる操作を待たずに、会話を共有する利用者に届ける。
func TestLogout_AnnouncesWentOffline(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.connections.wentOffline = []domain.UserID{alice.ID}

	if err := w.sessionKeeper().Logout(context.Background(), LogoutInput{Actor: as("alice"), Source: source}); err != nil {
		t.Fatal(err)
	}

	if len(w.presence.announced) != 1 {
		t.Fatalf("届けた回数が違う: %d", len(w.presence.announced))
	}
	if a := w.presence.announced[0]; a.subject != alice.ID || !slices.Equal(w.handlesOf(t, alice.ID, a.recipients), []string{"bob"}) {
		t.Fatalf("届けた内容が違う: %+v", a)
	}
	requireEvents(t, w.events, domain.EventLoggedOut)
}

// PS-02: 別のブラウザの接続があり、オフラインにならなければ、届けない。
func TestLogout_NoChangeNoAnnouncement(t *testing.T) {
	w := newWorld().loginAll()

	if err := w.sessionKeeper().Logout(context.Background(), LogoutInput{Actor: as("alice"), Source: source}); err != nil {
		t.Fatal(err)
	}
	if len(w.presence.announced) != 0 || w.users.idLookups != 0 || len(w.store.peerReads) != 0 {
		t.Fatal("変化がないのに、届けたか、保管先を読んだ")
	}
}

// PS-09: 変化を届ける手順が失敗しても、ログアウトは、完了する。エラーは、変化を届ける手順の名前で、
// 完了できなかったこととして記録する。届けない(届け終えていない利用者に残る)。
// 変化を届ける手順は、変わった利用者を読まない(DD-06)。宛先の読み取りだけが、失敗しうる。
func TestLogout_AnnouncementFailureIsRecordedButCompletes(t *testing.T) {
	for name, fail := range map[string]func(w *world){
		"宛先": func(w *world) { w.store.peersErr = errBoom },
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld().loginAll()
			w.connections.wentOffline = []domain.UserID{alice.ID}
			fail(w)

			if err := w.sessionKeeper().Logout(context.Background(), LogoutInput{Actor: as("alice"), Source: source}); err != nil {
				t.Fatalf("ログアウトが、完了しなかった: %v", err)
			}

			if len(w.presence.announced) != 0 {
				t.Fatal("届けた")
			}
			requireEvents(t, w.events, domain.EventOperationFailed, domain.EventLoggedOut)
			if e := w.events.events[0]; e.Operation != "announce presence" || e.Error != errBoom.Error() || e.UserID != alice.ID {
				t.Fatalf("記録の項目が違う: %+v", e)
			}
		})
	}
}

// PS-05: 同じブラウザでのログインし直しで、前のログイン状態の利用者がオフラインになれば、届ける。
func TestLogin_AnnouncesPreviousSessionWentOffline(t *testing.T) {
	w := newWorld()
	w.sessions.byCredential["previous"] = domain.Session{ID: "previous-session", UserID: bob.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}
	w.connections.wentOffline = []domain.UserID{bob.ID}

	if _, err := w.authenticator().Login(context.Background(), LoginInput{Credential: "previous", Contact: aliceContact, Secret: aliceSecret, Source: source}); err != nil {
		t.Fatal(err)
	}

	if len(w.presence.announced) != 1 || w.presence.announced[0].subject != bob.ID {
		t.Fatalf("届けた内容が違う: %+v", w.presence.announced)
	}
	requireEvents(t, w.events, domain.EventLoginSucceeded)

	// 失敗しても、ログインは、完了する(ログアウトと同じ)。
	w = newWorld()
	w.sessions.byCredential["previous"] = domain.Session{ID: "previous-session", UserID: bob.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}
	w.connections.wentOffline = []domain.UserID{bob.ID}
	w.store.peersErr = errBoom
	if _, err := w.authenticator().Login(context.Background(), LoginInput{Credential: "previous", Contact: aliceContact, Secret: aliceSecret, Source: source}); err != nil {
		t.Fatal(err)
	}
	requireEvents(t, w.events, domain.EventOperationFailed, domain.EventLoginSucceeded)
	if e := w.events.events[0]; e.Operation != "announce presence" {
		t.Fatalf("記録の操作の名前が違う: %+v", e)
	}
}

// PS-03、PS-09、ADR-039: 猶予の確認は、時刻の源の時刻を渡し、届け終えていない利用者の、すべてに、届ける。
func TestCheck_AnnouncesUndelivered(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.clock.now = testNow.Add(90 * time.Second)
	w.presence.undelivered = []domain.UserID{bob.ID, carol.ID}

	if err := w.presenceWatcher().Check(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(w.presence.expiredAt) != 1 || !w.presence.expiredAt[0].Equal(w.clock.now) {
		t.Fatalf("猶予を確かめた時刻が違う: %v", w.presence.expiredAt)
	}
	if len(w.presence.announced) != 2 {
		t.Fatalf("届けた回数が違う: %+v", w.presence.announced)
	}
	if a := w.presence.announced[0]; a.subject != bob.ID || !slices.Equal(w.handlesOf(t, bob.ID, a.recipients), []string{"alice"}) {
		t.Fatalf("bob の変化の届け方が違う: %+v", a)
	}
	// 会話を共有する利用者が居ない利用者も、届け終えたものとする(宛先は、空)。
	if a := w.presence.announced[1]; a.subject != carol.ID || len(a.recipients) != 0 {
		t.Fatalf("carol の変化の届け方が違う: %+v", a)
	}
	requireEvents(t, w.events)
}

// PS-19: 届け終えていない利用者が居なければ、保管先を読まない。
func TestCheck_NothingUndeliveredReadsNothing(t *testing.T) {
	w := newWorld()

	if err := w.presenceWatcher().Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.users.idLookups != 0 || len(w.store.peerReads) != 0 || len(w.presence.announced) != 0 {
		t.Fatal("保管先を読んだか、届けた")
	}
}

// PS-09: 1人のエラーで止めず、残りの利用者を試み、最初のエラーを返す。
func TestCheck_ContinuesAfterFailure(t *testing.T) {
	w := newWorld()
	w.presence.undelivered = []domain.UserID{bob.ID, carol.ID}
	w.store.peersErrFor = map[domain.UserID]error{bob.ID: errBoom}

	err := w.presenceWatcher().Check(context.Background())

	requireFailure(t, err)
	if len(w.presence.announced) != 1 || w.presence.announced[0].subject != carol.ID {
		t.Fatalf("残りの利用者に、届けていない: %+v", w.presence.announced)
	}
	requireEvents(t, w.events, domain.EventOperationFailed)
}

// DD-06: 変化を届ける手順は、変わった利用者を読まず、宛先だけを読む。宛先が居ない利用者は、宛先を空として、
// 届け終えたものとする。
func TestCheck_DoesNotReadSubject(t *testing.T) {
	w := newWorld()
	unknown := domain.UserID("00000000-0000-4000-8000-0000000000ff")
	w.presence.undelivered = []domain.UserID{unknown}

	if err := w.presenceWatcher().Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(w.presence.announced) != 1 || w.presence.announced[0].subject != unknown || len(w.presence.announced[0].recipients) != 0 {
		t.Fatalf("届け終えたものとしていない: %+v", w.presence.announced)
	}
	if w.users.idLookups != 0 || len(w.store.peerReads) != 1 {
		t.Fatalf("読み取りが違う: 利用者 %d 回、宛先 %v", w.users.idLookups, w.store.peerReads)
	}
}

// PS-08、ADR-040: 最初のメッセージで、会話が成立すると、配信の後に、双方に、相手のプレゼンスを届ける。
// 2通目と、保管済みのメッセージの送り直しでは、届けない。
func TestSend_IntroducesOnFirstMessage(t *testing.T) {
	w := newWorld().loginAll()
	sender := w.messageSender()
	ctx := context.Background()

	if _, err := sender.Send(ctx, SendMessageInput{Actor: as("carol"), Source: source, Peer: "alice", SendID: sendID1, Body: "hello"}); err != nil {
		t.Fatal(err)
	}
	if len(w.presence.introduced) != 1 {
		t.Fatalf("成立のときの配信の回数が違う: %d", len(w.presence.introduced))
	}
	if i := w.presence.introduced[0]; i.a != carol.ID || i.b != alice.ID || i.conversation != w.conversationOf(t, carol.ID, alice.ID) || !i.now.Equal(w.clock.now) {
		t.Fatalf("成立のときの配信が違う: %+v", i)
	}
	if i := slices.Index(w.log.calls, "presence.Introduce"); i < 0 || len(w.delivery.deliveries) != 1 {
		t.Fatalf("配信の後に、届けていない: %v", w.log.calls)
	}

	// 送り直しと、2通目。
	if _, err := sender.Send(ctx, SendMessageInput{Actor: as("carol"), Source: source, Peer: "alice", SendID: sendID1, Body: "hello"}); err != nil {
		t.Fatal(err)
	}
	if _, err := sender.Send(ctx, SendMessageInput{Actor: as("alice"), Source: source, Peer: "carol", SendID: sendID2, Body: "hi"}); err != nil {
		t.Fatal(err)
	}
	if len(w.presence.introduced) != 1 {
		t.Fatalf("2通目か、送り直しで、成立のときの配信を届けた: %d", len(w.presence.introduced))
	}
}
