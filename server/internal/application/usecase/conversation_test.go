package usecase

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 識別子による指定(ADR-048)と、会話の成立のときの読み直し(ADR-049)を確かめる。

// PF-13、ADR-048: 識別子による指定で、成立した会話の履歴を読み、送信できる。相手の識別名に依らない。
// 相手の特定の上限に数えず、上限に達している間も行える。
func TestConversationDesignation_ReadAndSend(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	conv := string(w.conversationOf(t, alice.ID, bob.ID))
	// bob が、識別名を変えた。
	renamed := bob
	renamed.Handle = domain.RestoreHandle("bobby")
	renamed.ProfileRevision = 2
	w.users.set(renamed)
	w.limiter.exceeded[domain.LimitPeerLookupPerUser] = true
	w.limiter.admitted = nil
	ctx := context.Background()

	sent, err := w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as("alice"), Source: source, Conversation: conv, SendID: sendID2, Body: "after rename"})
	if err != nil {
		t.Fatal(err)
	}
	if sent.Message.ConversationID != conv || !sent.Message.Own || sent.Message.Seq != 2 {
		t.Fatalf("送信の出力が違う: %+v", sent.Message)
	}
	d := w.delivery.deliveries[len(w.delivery.deliveries)-1]
	if d.participants[1].Handle.String() != "bobby" {
		t.Fatalf("配信の参加者が違う: %+v", d.participants)
	}

	out, err := w.historyReader().ReadConversation(ctx, ReadConversationHistoryInput{Actor: as("alice"), Source: source, Conversation: conv})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Established || out.ConversationID != conv || out.Peer != (ProfileView{Handle: "bobby", DisplayName: "Bob", Revision: 2}) || len(out.Messages) != 2 {
		t.Fatalf("履歴の出力が違う: %+v", out)
	}
	if got := w.limiter.admittedOf(domain.LimitPeerLookupPerUser); len(got) != 0 {
		t.Fatalf("相手の特定の上限に数えた: %+v", got)
	}

	// 位置の指定は、識別名による指定と同じに扱う。
	out, err = w.historyReader().ReadConversation(ctx, ReadConversationHistoryInput{Actor: as("bob"), Source: source, Conversation: conv, After: "1", HasAfter: true})
	if err != nil || len(out.Messages) != 1 || out.Messages[0].Own || out.Peer.Handle != "alice" {
		t.Fatalf("位置より後: %+v, %v", out, err)
	}
}

// PF-16、ADR-048: 参加者でない会話は、存在しない会話と同じ NotFound とし、前者だけを、認可の拒否として記録する。
// 形式が正しくない識別子は、InvalidInput とする。どちらも、相手の特定の上限に数えない。
func TestConversationDesignation_Rejections(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	conv := string(w.conversationOf(t, alice.ID, bob.ID))
	w.limiter.admitted = nil
	ctx := context.Background()

	read := func(name, id string) error {
		_, err := w.historyReader().ReadConversation(ctx, ReadConversationHistoryInput{Actor: as(name), Source: source, Conversation: id})
		return err
	}
	send := func(name, id string) error {
		_, err := w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as(name), Source: source, Conversation: id, SendID: sendID2, Body: "x"})
		return err
	}
	for opName, op := range map[string]func(name, id string) error{"履歴": read, "送信": send} {
		t.Run(opName, func(t *testing.T) {
			w.events.events = nil
			requireRejection(t, op("carol", conv), NotFound)
			requireEvents(t, w.events, domain.EventAuthorizationDenied)
			if e := w.events.events[0]; e.UserID != carol.ID || e.Source != source {
				t.Fatalf("記録の項目が違う: %+v", e)
			}

			w.events.events = nil
			requireRejection(t, op("carol", "c0000000-0000-4000-8000-0000000000ff"), NotFound)
			for _, bad := range []string{"", "C0000000-0000-4000-8000-000000000001", "x' OR '1'='1", conv + "0"} {
				requireRejection(t, op("carol", bad), InvalidInput)
			}
			requireEvents(t, w.events)
		})
	}
	if len(w.limiter.admittedOf(domain.LimitPeerLookupPerUser)) != 0 {
		t.Fatal("相手の特定の上限に数えた")
	}
	if len(w.store.messages) != 1 {
		t.Fatal("参加者でない会話に、保管した")
	}
}

// DD-17: 識別子による指定の送信の、拒否の順。ログイン状態 → 形式 → 会話の識別子の形式 → 見つからない → 本文 →
// 送信の識別子の形式。
func TestSendToConversation_RejectionOrder(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	conv := string(w.conversationOf(t, alice.ID, bob.ID))
	ctx := context.Background()
	send := func(in SendConversationMessageInput) error {
		in.Source = source
		_, err := w.messageSender().SendToConversation(ctx, in)
		return err
	}

	requireRejection(t, send(SendConversationMessageInput{Actor: as("nobody"), Malformed: true}), Unauthenticated)
	requireRejection(t, send(SendConversationMessageInput{Actor: as("alice"), Malformed: true, Conversation: "bad"}), InvalidInput)
	requireRejection(t, send(SendConversationMessageInput{Actor: as("alice"), Conversation: "bad", Body: ""}), InvalidInput)
	requireRejection(t, send(SendConversationMessageInput{Actor: as("alice"), Conversation: "c0000000-0000-4000-8000-0000000000ff", Body: ""}), NotFound)
	requireRejection(t, send(SendConversationMessageInput{Actor: as("alice"), Conversation: conv, Body: "", SendID: "bad"}), InvalidBody)
	requireRejection(t, send(SendConversationMessageInput{Actor: as("alice"), Conversation: conv, Body: "ok", SendID: "bad"}), InvalidInput)
}

// PF-13: 別の会話の、保管済みの送信の識別子は、別の会話との一致として拒否する。同じ会話の送り直しは、完了とする。
func TestSendToConversation_Duplicate(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	w.establish(t, "alice", "carol")
	withBob := string(w.conversationOf(t, alice.ID, bob.ID))
	withCarol := string(w.conversationOf(t, alice.ID, carol.ID))
	ctx := context.Background()

	first, err := w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as("alice"), Source: source, Conversation: withBob, SendID: sendID2, Body: "x"})
	if err != nil {
		t.Fatal(err)
	}
	again, err := w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as("alice"), Source: source, Conversation: withBob, SendID: sendID2, Body: "x"})
	if err != nil || again.Message.Seq != first.Message.Seq {
		t.Fatalf("送り直しが、完了しない: %+v, %v", again, err)
	}
	_, err = w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as("alice"), Source: source, Conversation: withCarol, SendID: sendID2, Body: "x"})
	requireRejection(t, err, InvalidInput)
}

// PF-11、ADR-049、DD-05: 会話の成立のときは、保管が確定した後に、2人を読み直し、その値で配信する。
// 成立の前に読んだ値と、保管の後の値が異なる場合に、後の値が届く。
func TestSend_ReloadsParticipantsOnEstablishment(t *testing.T) {
	w := newWorld().loginAll()
	renamed := alice
	renamed.DisplayName = domain.RestoreDisplayName("Alice A")
	renamed.ProfileRevision = 2
	w.store.afterTx = func() { w.users.set(renamed) }

	out, err := w.messageSender().Send(context.Background(), SendMessageInput{Actor: as("carol"), Source: source, Peer: "alice", SendID: sendID1, Body: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	d := w.delivery.deliveries[0]
	if d.participants[1] != renamed || d.participants[0] != carol {
		t.Fatalf("読み直した値で、配信していない: %+v", d.participants)
	}
	if !out.Message.Own || out.Message.ConversationID == "" {
		t.Fatalf("出力が違う: %+v", out.Message)
	}

	// 2通目は、読み直さない。
	w.store.afterTx = nil
	lookups := w.users.idLookups
	if _, err := w.messageSender().Send(context.Background(), SendMessageInput{Actor: as("carol"), Source: source, Peer: "alice", SendID: sendID2, Body: "again"}); err != nil {
		t.Fatal(err)
	}
	if w.users.idLookups != lookups {
		t.Fatal("2通目で、読み直した")
	}
}

// PF-11、ADR-049: 読み直しに失敗した場合は、保管の前に読んだ値で配信し、送信は、完了とする。手順の名前で記録する。
func TestSend_ReloadFailureFallsBack(t *testing.T) {
	w := newWorld().loginAll()
	w.users.idErr = errBoom

	out, err := w.messageSender().Send(context.Background(), SendMessageInput{Actor: as("carol"), Source: source, Peer: "alice", SendID: sendID1, Body: "hello"})
	if err != nil || out.Message.Seq != 1 {
		t.Fatalf("完了しなかった: %+v, %v", out, err)
	}
	if d := w.delivery.deliveries[0]; d.participants[0] != carol || d.participants[1] != alice {
		t.Fatalf("保管の前に読んだ値で、配信していない: %+v", d.participants)
	}
	if len(w.presence.introduced) != 1 {
		t.Fatal("成立のときのプレゼンスを届けていない")
	}
	requireEvents(t, w.events, domain.EventOperationFailed, domain.EventOperationFailed)
	for _, e := range w.events.events {
		if e.Operation != "reload participants" || e.UserID != carol.ID {
			t.Fatalf("記録の項目が違う: %+v", e)
		}
	}
}

// ADR-048、ADR-049: 相手の特定は、成立した会話がある場合だけ、会話の識別子と、プロフィールの番号を返す。
func TestFind_EstablishedCarriesConversation(t *testing.T) {
	w := newWorld().loginAll()
	w.establish(t, "alice", "bob")
	ctx := context.Background()

	out, err := w.peerFinder().Find(ctx, FindPeerInput{Actor: as("alice"), Source: source, Handle: "BOB"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Established || out.ConversationID != string(w.conversationOf(t, alice.ID, bob.ID)) || out.Revision != 1 || out.Peer.Handle != "bob" {
		t.Fatalf("出力が違う: %+v", out)
	}
	out, err = w.peerFinder().Find(ctx, FindPeerInput{Actor: as("alice"), Source: source, Handle: "carol"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Established || out.ConversationID != "" || out.Revision != 0 {
		t.Fatalf("成立していない相手に、会話を返した: %+v", out)
	}
}

// PF-17、ADR-049: 接続の受け付けは、登録の後の確かめ直しが読んだ利用者を、本人のプロフィールとする。
func TestAccept_SelfIsReadAfterRegistration(t *testing.T) {
	w := newWorld().loginAll()
	renamed := alice
	renamed.Handle = domain.RestoreHandle("alice_new")
	renamed.ProfileRevision = 2
	w.sessions.afterFind = func() {
		w.sessions.afterFind = nil
		w.users.set(renamed)
	}

	out, err := w.connectionKeeper().Accept(context.Background(), AcceptConnectionInput{Actor: as("alice"), Source: source, Connection: &fakeSink{}})
	if err != nil {
		t.Fatal(err)
	}
	if out.Self != (ProfileView{Handle: "alice_new", DisplayName: "Alice", Revision: 2}) {
		t.Fatalf("本人のプロフィールが違う: %+v", out.Self)
	}
}
