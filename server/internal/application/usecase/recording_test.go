package usecase

import (
	"context"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// failureCase は、公開するメソッドと、失敗させるポートの組である。
// call は、準備を済ませた world に対して、メソッドを1回呼び、エラーを返す。
type failureCase struct {
	name      string
	operation string
	fail      func(w *world)
	call      func(t *testing.T, w *world) error
}

// RL-32: ユースケースの公開するメソッドは、どのポートが失敗しても、完了できなかったことを返し、
// operation_failed を、1回だけ記録する。記録の通り道(attempt)を通さないメソッドを加えると、
// このテストが検出する。公開するメソッドを加えたときは、ここに加える。
func TestOperationFailure_IsRecordedExactlyOnce(t *testing.T) {
	for _, tt := range failureCases() {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			tt.fail(w)

			err := tt.call(t, w)

			requireFailure(t, err)
			if got := w.events.count(domain.EventOperationFailed); got != 1 {
				t.Fatalf("operation_failed の回数が違う: %d(%v)", got, w.events.kinds())
			}
			for _, e := range w.events.events {
				if e.Kind != domain.EventOperationFailed {
					continue
				}
				if e.Operation != tt.operation || e.Error != errBoom.Error() {
					t.Fatalf("記録の項目が違う: %+v", e)
				}
			}
		})
	}
}

func failureCases() []failureCase {
	ctx := context.Background()

	requestSignup := func(_ *testing.T, w *world) error {
		return w.signupRequester().Request(ctx, RequestSignupInput{Contact: newContact, Source: source})
	}
	completeSignup := func(t *testing.T, w *world) error {
		// 申し込みは、失敗させる前の状態で、直接に置く。
		w.signups.byContact[newContact] = fakeSignup{credential: "signup-credential", expiresAt: testNow.Add(domain.SignupLifetime)}
		return w.signupCompleter().Complete(ctx, CompleteSignupInput{Credential: "signup-credential", Handle: "dave", DisplayName: "Dave", Secret: newSecret, Source: source})
	}
	login := func(_ *testing.T, w *world) error {
		w.sessions.byCredential["previous"] = domain.Session{ID: "previous-session", UserID: bob.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}
		_, err := w.authenticator().Login(ctx, LoginInput{Credential: "previous", Contact: aliceContact, Secret: aliceSecret, Source: source})
		return err
	}
	current := func(_ *testing.T, w *world) error {
		_, err := w.sessionKeeper().Current(ctx, CurrentSessionInput{Credential: "c1", Source: source})
		return err
	}
	logout := func(_ *testing.T, w *world) error {
		w.sessions.byCredential["c1"] = domain.Session{ID: "s1", UserID: alice.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}
		return w.sessionKeeper().Logout(ctx, LogoutInput{Actor: Actor{Credential: "c1", SessionID: "s1"}, Source: source})
	}
	sweep := func(_ *testing.T, w *world) error {
		return w.housekeeper().Sweep(ctx)
	}
	findPeer := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.peerFinder().Find(ctx, FindPeerInput{Actor: as("alice"), Source: source, Handle: "bob"})
		return err
	}
	readHistory := func(_ *testing.T, w *world) error {
		w.loginAll()
		// 履歴の取得まで進むように、会話を成立させておく。
		w.store.conversations = append(w.store.conversations, domain.Conversation{ID: "c0000000-0000-4000-8000-000000000001", Pair: mustPair(alice.ID, bob.ID)})
		_, err := w.historyReader().Read(ctx, ReadHistoryInput{Actor: as("alice"), Source: source, Peer: "bob"})
		return err
	}
	listConversations := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.conversationLister().List(ctx, ListConversationsInput{Actor: as("alice"), Source: source})
		return err
	}
	resend := func(_ *testing.T, w *world) error {
		w.loginAll()
		// 保管済みのメッセージの送り直し。数えた1回を戻す手順(Forgive)まで進む。
		w.store.conversations = append(w.store.conversations, domain.Conversation{ID: "c0000000-0000-4000-8000-000000000001", Pair: mustPair(alice.ID, bob.ID)})
		w.store.messages = append(w.store.messages, domain.Message{ConversationID: "c0000000-0000-4000-8000-000000000001", Seq: 1, SenderID: alice.ID, SendID: domain.RestoreSendID(sendID1), Body: domain.RestoreBody("hello")})
		_, err := w.messageSender().Send(ctx, SendMessageInput{Actor: as("alice"), Source: source, Peer: "bob", SendID: sendID1, Body: "hello"})
		return err
	}
	send := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.messageSender().Send(ctx, SendMessageInput{Actor: as("alice"), Source: source, Peer: "bob", SendID: sendID1, Body: "hello"})
		return err
	}
	accept := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.connectionKeeper().Accept(ctx, AcceptConnectionInput{Actor: as("alice"), Source: source, Connection: &fakeSink{}})
		return err
	}
	// establishAliceBob は、alice と bob の、成立した会話を置く(識別子による指定のため)。
	const convAB = domain.ConversationID("c0000000-0000-4000-8000-000000000001")
	establishAliceBob := func(w *world) {
		w.store.conversations = append(w.store.conversations, domain.Conversation{ID: convAB, Pair: mustPair(alice.ID, bob.ID)})
		w.store.lastMessages[convAB] = domain.Message{ConversationID: convAB, Seq: 1}
	}
	readConversation := func(_ *testing.T, w *world) error {
		w.loginAll()
		establishAliceBob(w)
		_, err := w.historyReader().ReadConversation(ctx, ReadConversationHistoryInput{Actor: as("alice"), Source: source, Conversation: string(convAB)})
		return err
	}
	sendConversation := func(_ *testing.T, w *world) error {
		w.loginAll()
		establishAliceBob(w)
		_, err := w.messageSender().SendToConversation(ctx, SendConversationMessageInput{Actor: as("alice"), Source: source, Conversation: string(convAB), SendID: sendID1, Body: "hello"})
		return err
	}
	saveProfile := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.profileEditor().Save(ctx, SaveProfileInput{Actor: as("alice"), Source: source, DisplayName: "Alice A", HasDisplayName: true})
		return err
	}
	checkPresence := func(_ *testing.T, w *world) error {
		w.presence.undelivered = []domain.UserID{bob.ID}
		return w.presenceWatcher().Check(ctx)
	}

	requestReset := func(_ *testing.T, w *world) error {
		return w.secretResetRequester().Request(ctx, RequestSecretResetInput{Contact: aliceContact, Source: source})
	}
	completeReset := func(_ *testing.T, w *world) error {
		w.placeAliceReset("reset-credential")
		return w.secretResetCompleter().Complete(ctx, CompleteSecretResetInput{Credential: "reset-credential", Secret: newSecret, Source: source})
	}
	changeSecret := func(_ *testing.T, w *world) error {
		w.loginAll()
		return w.secretChanger().Change(ctx, ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: newSecret})
	}
	readContact := func(_ *testing.T, w *world) error {
		w.loginAll()
		_, err := w.ownContactReader().Read(ctx, ReadOwnContactInput{Actor: as("alice"), Source: source})
		return err
	}
	requestChange := func(_ *testing.T, w *world) error {
		w.loginAll()
		return w.contactChangeRequester().Request(ctx, RequestContactChangeInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Contact: newContact})
	}
	completeChange := func(_ *testing.T, w *world) error {
		w.loginAll()
		w.putAliceChange("change-credential", newContact)
		return w.contactChangeCompleter().Complete(ctx, CompleteContactChangeInput{Actor: as("alice"), Source: source, Credential: "change-credential"})
	}
	return []failureCase{
		{"再設定の申し込み/上限", "request secret reset", func(w *world) { w.limiter.err = errBoom }, requestReset},

		{"再設定の完了/上限", "complete secret reset", func(w *world) { w.limiter.err = errBoom }, completeReset},
		{"再設定の完了/申し込みを探す", "complete secret reset", func(w *world) { w.resets.findErr = errBoom }, completeReset},
		{"再設定の完了/本人", "complete secret reset", func(w *world) { w.users.err = errBoom }, completeReset},
		{"再設定の完了/秘密の計算", "complete secret reset", func(w *world) { w.hasher.err = errBoom }, completeReset},
		{"再設定の完了/直列にする", "complete secret reset", func(w *world) { w.store.accountErrs["SerializeReplacements"] = errBoom }, completeReset},
		{"再設定の完了/使用済みにする", "complete secret reset", func(w *world) { w.store.accountErrs["ConsumeSecretReset"] = errBoom }, completeReset},
		{"再設定の完了/置き換える", "complete secret reset", func(w *world) { w.store.accountErrs["ReplaceSecret"] = errBoom }, completeReset},
		{"再設定の完了/無効にする", "complete secret reset", func(w *world) { w.store.accountErrs["RevokeSessions"] = errBoom }, completeReset},
		{"再設定の完了/確定", "complete secret reset", func(w *world) { w.store.commitErr = errBoom }, completeReset},

		{"秘密の変更/確認", "change secret", func(w *world) { w.sessions.findErr = errBoom }, changeSecret},
		{"秘密の変更/上限", "change secret", func(w *world) { w.limiter.err = errBoom }, changeSecret},
		{"秘密の変更/本人", "change secret", func(w *world) { w.users.err = errBoom }, changeSecret},
		{"秘密の変更/照合と計算", "change secret", func(w *world) { w.hasher.err = errBoom }, changeSecret},
		{"秘密の変更/直列にする", "change secret", func(w *world) { w.store.accountErrs["SerializeReplacements"] = errBoom }, changeSecret},
		{"秘密の変更/ログイン状態の確かめ直し", "change secret", func(w *world) { w.store.accountErrs["ConfirmSession"] = errBoom }, changeSecret},
		{"秘密の変更/秘密の確かめ直し", "change secret", func(w *world) { w.store.accountErrs["ConfirmSecret"] = errBoom }, changeSecret},
		{"秘密の変更/置き換える", "change secret", func(w *world) { w.store.accountErrs["ReplaceSecret"] = errBoom }, changeSecret},
		{"秘密の変更/無効にする", "change secret", func(w *world) { w.store.accountErrs["RevokeSessions"] = errBoom }, changeSecret},
		{"秘密の変更/確定", "change secret", func(w *world) { w.store.commitErr = errBoom }, changeSecret},

		{"本人の連絡先/確認", "read own contact", func(w *world) { w.sessions.findErr = errBoom }, readContact},
		{"本人の連絡先/本人", "read own contact", func(w *world) { w.users.err = errBoom }, readContact},

		{"連絡先の変更の申し込み/確認", "request contact change", func(w *world) { w.sessions.findErr = errBoom }, requestChange},
		{"連絡先の変更の申し込み/上限", "request contact change", func(w *world) { w.limiter.err = errBoom }, requestChange},
		{"連絡先の変更の申し込み/本人", "request contact change", func(w *world) { w.users.err = errBoom }, requestChange},
		{"連絡先の変更の申し込み/照合", "request contact change", func(w *world) { w.hasher.err = errBoom }, requestChange},
		{"連絡先の変更の申し込み/以前の申し込みを消す", "request contact change", func(w *world) { w.changes.discardErr = errBoom }, requestChange},

		{"連絡先の変更の完了/確認", "complete contact change", func(w *world) { w.sessions.findErr = errBoom }, completeChange},
		{"連絡先の変更の完了/直列にする", "complete contact change", func(w *world) { w.store.accountErrs["SerializeReplacements"] = errBoom }, completeChange},
		{"連絡先の変更の完了/ログイン状態の確かめ直し", "complete contact change", func(w *world) { w.store.accountErrs["ConfirmSession"] = errBoom }, completeChange},
		{"連絡先の変更の完了/使用済みにする", "complete contact change", func(w *world) { w.store.accountErrs["ConsumeContactChange"] = errBoom }, completeChange},
		{"連絡先の変更の完了/置き換える", "complete contact change", func(w *world) { w.store.accountErrs["ReplaceContact"] = errBoom }, completeChange},
		{"連絡先の変更の完了/再設定の申し込みを消す", "complete contact change", func(w *world) { w.store.accountErrs["DiscardSecretResets"] = errBoom }, completeChange},
		{"連絡先の変更の完了/確定", "complete contact change", func(w *world) { w.store.commitErr = errBoom }, completeChange},

		{"登録の申し込み/上限", "request signup", func(w *world) { w.limiter.err = errBoom }, requestSignup},
		{"登録の申し込み/利用者", "request signup", func(w *world) { w.users.err = errBoom }, requestSignup},
		{"登録の申し込み/資格の生成", "request signup", func(w *world) { w.credentials.err = errBoom }, requestSignup},
		{"登録の申し込み/申し込みを置く", "request signup", func(w *world) { w.signups.putErr = errBoom }, requestSignup},
		{"登録の申し込み/案内", "request signup", func(w *world) { w.notices.err = errBoom }, requestSignup},

		{"登録の完了/上限", "complete signup", func(w *world) { w.limiter.err = errBoom }, completeSignup},
		{"登録の完了/申し込みを探す", "complete signup", func(w *world) { w.signups.findErr = errBoom }, completeSignup},
		{"登録の完了/秘密の計算", "complete signup", func(w *world) { w.hasher.err = errBoom }, completeSignup},
		{"登録の完了/使用済みにする", "complete signup", func(w *world) { w.store.consumeErr = errBoom }, completeSignup},
		{"登録の完了/利用者を作る", "complete signup", func(w *world) { w.store.createUserErr = errBoom }, completeSignup},
		{"登録の完了/確定", "complete signup", func(w *world) { w.store.commitErr = errBoom }, completeSignup},

		{"ログイン/上限", "login", func(w *world) { w.limiter.err = errBoom }, login},
		{"ログイン/利用者", "login", func(w *world) { w.users.err = errBoom }, login},
		{"ログイン/照合", "login", func(w *world) { w.hasher.err = errBoom }, login},
		{"ログイン/無効にする", "login", func(w *world) { w.sessions.revokeErr = errBoom }, login},
		{"ログイン/資格の生成", "login", func(w *world) { w.credentials.err = errBoom }, login},
		{"ログイン/ログイン状態を作る", "login", func(w *world) { w.sessions.createErr = errBoom }, login},

		{"ログイン状態を確かめる/ログイン状態", "current session", func(w *world) { w.sessions.findErr = errBoom }, current},

		{"ログアウト/確認", "logout", func(w *world) { w.sessions.findErr = errBoom }, logout},
		{"ログアウト/無効にする", "logout", func(w *world) { w.sessions.revokeErr = errBoom }, logout},

		{"相手の特定/確認", "find peer", func(w *world) { w.sessions.findErr = errBoom }, findPeer},
		{"相手の特定/利用者", "find peer", func(w *world) { w.users.err = errBoom }, findPeer},
		{"相手の特定/会話", "find peer", func(w *world) { w.store.findDirectErr = errBoom }, findPeer},
		{"相手の特定/上限", "find peer", func(w *world) { w.limiter.err = errBoom }, findPeer},

		{"履歴/確認", "read history", func(w *world) { w.sessions.findErr = errBoom }, readHistory},
		{"履歴/利用者", "read history", func(w *world) { w.users.err = errBoom }, readHistory},
		{"履歴/会話", "read history", func(w *world) { w.store.findDirectErr = errBoom }, readHistory},
		{"履歴/メッセージ", "read history", func(w *world) { w.store.listErr = errBoom }, readHistory},

		{"履歴(識別子)/確認", "read conversation history", func(w *world) { w.sessions.findErr = errBoom }, readConversation},
		{"履歴(識別子)/会話", "read conversation history", func(w *world) { w.store.findConvErr = errBoom }, readConversation},
		{"履歴(識別子)/相手", "read conversation history", func(w *world) { w.users.idErr = errBoom }, readConversation},
		{"履歴(識別子)/メッセージ", "read conversation history", func(w *world) { w.store.listErr = errBoom }, readConversation},

		{"送信(識別子)/確認", "send conversation message", func(w *world) { w.sessions.findErr = errBoom }, sendConversation},
		{"送信(識別子)/会話", "send conversation message", func(w *world) { w.store.findConvErr = errBoom }, sendConversation},
		{"送信(識別子)/相手", "send conversation message", func(w *world) { w.users.idErr = errBoom }, sendConversation},
		{"送信(識別子)/上限", "send conversation message", func(w *world) { w.limiter.err = errBoom }, sendConversation},
		{"送信(識別子)/追記", "send conversation message", func(w *world) { w.store.appendErr = errBoom }, sendConversation},
		{"送信(識別子)/確定", "send conversation message", func(w *world) { w.store.commitErr = errBoom }, sendConversation},

		{"プロフィールの保存/確認", "save profile", func(w *world) { w.sessions.findErr = errBoom }, saveProfile},
		{"プロフィールの保存/上限", "save profile", func(w *world) { w.limiter.err = errBoom }, saveProfile},
		{"プロフィールの保存/置き換える", "save profile", func(w *world) { w.users.replaceErr = errBoom }, saveProfile},
		{"プロフィールの保存/数えた1回を戻す", "save profile", func(w *world) {
			w.limiter.forgiveErr = errBoom
			// 比べた後に、ほかの端末が、同じ内容に変えていた(DD-20)。
			w.users.beforeReplace = func() {
				changed := alice
				changed.DisplayName = domain.RestoreDisplayName("Alice A")
				changed.ProfileRevision = 2
				w.users.set(changed)
			}
		}, saveProfile},

		{"一覧/確認", "list conversations", func(w *world) { w.sessions.findErr = errBoom }, listConversations},
		{"一覧/会話", "list conversations", func(w *world) { w.store.listConvErr = errBoom }, listConversations},

		{"送信/送り直しで、数えた1回を戻す", "send message", func(w *world) { w.limiter.forgiveErr = errBoom }, resend},
		{"送信/確認", "send message", func(w *world) { w.sessions.findErr = errBoom }, send},
		{"送信/利用者", "send message", func(w *world) { w.users.err = errBoom }, send},
		{"送信/上限", "send message", func(w *world) { w.limiter.err = errBoom }, send},
		{"送信/追記", "send message", func(w *world) { w.store.appendErr = errBoom }, send},
		{"送信/確定", "send message", func(w *world) { w.store.commitErr = errBoom }, send},

		{"接続の受け付け/確認", "accept connection", func(w *world) { w.sessions.findErr = errBoom }, accept},
		{"接続の受け付け/登録の後の確認", "accept connection", func(w *world) { w.sessions.failFindFrom = 2 }, accept},
		{"接続の受け付け/会話を共有する利用者", "accept connection", func(w *world) { w.store.peersErr = errBoom }, accept},

		{"猶予の確認/宛先", "check presence", func(w *world) { w.store.peersErr = errBoom }, checkPresence},

		{"片付け/ログイン状態", "sweep", func(w *world) { w.sessions.deleteErr = errBoom }, sweep},
		{"片付け/申し込み", "sweep", func(w *world) { w.signups.deleteErr = errBoom }, sweep},
		{"片付け/再設定の申し込み", "sweep", func(w *world) { w.resets.deleteErr = errBoom }, sweep},
		{"片付け/連絡先の変更の申し込み", "sweep", func(w *world) { w.changes.deleteErr = errBoom }, sweep},
	}
}

// ログインで、照合する相手がない場合の計算(VerifyDummy)の失敗も、同じく記録する。
func TestLogin_DummyVerificationFailure(t *testing.T) {
	w := newWorld()
	w.hasher.err = errBoom

	_, err := w.authenticator().Login(context.Background(), LoginInput{Contact: "nobody@example.com", Secret: aliceSecret, Source: source})

	requireFailure(t, err)
	requireEvents(t, w.events, domain.EventOperationFailed)
}

func mustPair(a, b domain.UserID) domain.DirectPair {
	pair, err := domain.NewDirectPair(a, b)
	if err != nil {
		panic(err)
	}
	return pair
}

// RL-32: エラーの記録には、特定できていれば、利用者を添える。
func TestOperationFailure_RecordsIdentifiedUser(t *testing.T) {
	w := newWorld().loginAll()
	w.store.appendErr = errBoom

	_, err := w.messageSender().Send(context.Background(), SendMessageInput{Actor: as("alice"), Source: source, Peer: "bob", SendID: sendID1, Body: "hello"})

	requireFailure(t, err)
	requireEvents(t, w.events, domain.EventOperationFailed)
	if e := w.events.events[0]; e.UserID != alice.ID || e.Source != source || e.Operation != "send message" {
		t.Fatalf("記録の項目が違う: %+v", e)
	}
}
