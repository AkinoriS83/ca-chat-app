package usecase

import (
	"context"
	"reflect"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ---- 再設定の申し込み ----

// SC-01、SC-02、SC-26、ADR-043: 受け付けは、連絡先の検証、上限、記録、預けることだけを行う。連絡先から、利用者を
// 調べず、申し込みを置かない。登録されているかどうかで、行うことが変わらない。
func TestRequestSecretReset_Accepts(t *testing.T) {
	for _, contact := range []string{" Alice@Example.COM ", "nobody@example.com"} {
		t.Run(contact, func(t *testing.T) {
			w := newWorld()

			err := w.secretResetRequester().Request(context.Background(), RequestSecretResetInput{Contact: contact, DisplayLanguage: "ja", Source: source})
			if err != nil {
				t.Fatal(err)
			}

			normalized, _ := domain.NewContact(contact)
			want := []domain.PendingNotice{{Kind: domain.NoticeSecretReset, Contact: normalized, Language: domain.DisplayLanguageJapanese, AcceptedAt: testNow, Source: source}}
			if !reflect.DeepEqual(w.pending.held, want) {
				t.Fatalf("預けたものが違う: %+v", w.pending.held)
			}
			if w.resets.placed != 0 || w.users.accountLookups != 0 || w.users.idLookups != 0 || len(w.notices.sent) != 0 {
				t.Fatal("受け付けの中で、保管先か、案内に触れた")
			}
			if want := []domain.Limit{w.rules.SecretResetRequestBySource(source), w.rules.SecretResetRequestByContact(normalized)}; !reflect.DeepEqual(w.limiter.admitted, want) {
				t.Fatalf("数えたものが違う: %+v", w.limiter.admitted)
			}
			requireEvents(t, w.events, domain.EventSecretResetRequested)
			if e := w.events.events[0]; e.UserID != "" || e.Source != source {
				t.Fatalf("記録の項目が違う: %+v", e)
			}
		})
	}
}

// R-3、SC-24: 連絡先の規則が、上限より先である。上限を超えると、預けない。
func TestRequestSecretReset_Rejections(t *testing.T) {
	w := newWorld()
	w.limiter.exceeded[domain.LimitSecretResetRequestPerContact] = true

	requireInvalidFields(t, w.secretResetRequester().Request(context.Background(), RequestSecretResetInput{Contact: "not-a-contact", Source: source}), FieldContact)
	if len(w.limiter.admitted) != 0 {
		t.Fatal("規則を満たさない申し込みを、数えた")
	}
	requireRejection(t, w.secretResetRequester().Request(context.Background(), RequestSecretResetInput{Contact: aliceContact, Source: source}), RateLimited)
	if len(w.pending.held) != 0 {
		t.Fatal("上限を超えた申し込みを、預けた")
	}
	requireEvents(t, w.events, domain.EventLimitExceeded)
}

// ADR-043: 預かる数が上限に達していれば、完了できなかったことを返す。受け付けたことは、記録済みである。
func TestRequestSecretReset_QueueFull(t *testing.T) {
	w := newWorld()
	w.pending.capacity = 0

	requireFailure(t, w.secretResetRequester().Request(context.Background(), RequestSecretResetInput{Contact: aliceContact, Source: source}))
	requireEvents(t, w.events, domain.EventSecretResetRequested, domain.EventOperationFailed)
}

// ---- 再設定の完了 ----

// SC-01、SC-07、SC-09: 再設定の完了は、秘密を置き換え、その利用者の、すべてのログイン状態を無効にし、接続を閉じる。
// ログインの、連絡先ごとの計数を、0に戻す。ログイン状態は、与えない。他の利用者のログイン状態は、変わらない。
func TestCompleteSecretReset_Completes(t *testing.T) {
	w := newWorld().loginAll()
	w.sessions.byCredential["alice-second"] = domain.Session{ID: "alice-second-session", UserID: alice.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}
	w.placeAliceReset("reset-credential")

	err := w.secretResetCompleter().Complete(context.Background(), CompleteSecretResetInput{Credential: "reset-credential", Secret: newSecret, Source: source})
	if err != nil {
		t.Fatal(err)
	}

	if got := w.users.accounts[aliceContact].secret; got != fakeHashOf(newSecret) {
		t.Fatalf("秘密が、置き換わっていない: %q", got)
	}
	for credential, s := range w.sessions.byCredential {
		if s.UserID == alice.ID {
			t.Fatalf("alice のログイン状態が残った: %s", credential)
		}
	}
	if _, found := w.sessions.byCredential[as("bob").Credential]; !found {
		t.Fatal("bob のログイン状態を、無効にした")
	}
	if len(w.connections.closedSessions) != 2 {
		t.Fatalf("閉じた接続が違う: %v", w.connections.closedSessions)
	}
	if len(w.resets.byUser) != 0 {
		t.Fatal("申し込みが、使用済みになっていない")
	}
	if want := []domain.Limit{w.rules.LoginFailureByContact(domain.RestoreContact(aliceContact))}; !reflect.DeepEqual(w.limiter.reset, want) {
		t.Fatalf("0に戻したものが違う: %+v", w.limiter.reset)
	}
	if w.sessions.created != 0 {
		t.Fatal("ログイン状態を、与えた")
	}
	// 秘密の計算は、現在の秘密との照合と、保管する形への計算の2回である(SC-D4)。
	if w.hasher.verifies != 1 || w.hasher.hashes != 1 || w.hasher.hashedDuring {
		t.Fatalf("秘密の計算が違う: %d, %d, %v", w.hasher.verifies, w.hasher.hashes, w.hasher.hashedDuring)
	}
	if want := []string{"SerializeReplacements", "ConsumeSecretReset", "ReplaceSecret", "RevokeSessions"}; !reflect.DeepEqual(w.store.calls, want) {
		t.Fatalf("トランザクションの中の操作が違う: %v", w.store.calls)
	}
	requireEvents(t, w.events, domain.EventSecretResetCompleted)
	if e := w.events.events[0]; e.UserID != alice.ID || e.Source != source {
		t.Fatalf("記録の項目が違う: %+v", e)
	}
}

// SC-05、SC-06、SC-D4: 拒否の順は、上限、資格、秘密の規則である。資格が無効な要求の応答は、秘密の内容に依らない。
// 現在の秘密と同じ秘密は、規則を満たさない。拒否では、秘密と、申し込みは、変わらない。
func TestCompleteSecretReset_Rejections(t *testing.T) {
	ctx := context.Background()
	w := newWorld()
	w.placeAliceReset("reset-credential")
	complete := func(credential, secret string) error {
		return w.secretResetCompleter().Complete(ctx, CompleteSecretResetInput{Credential: credential, Secret: secret, Source: source})
	}

	for _, secret := range []string{"short", aliceSecret, newSecret} {
		requireRejection(t, complete("wrong-credential", secret), InvalidSecretResetCredential)
	}
	if w.hasher.calculations() != 0 {
		t.Fatal("資格が無効な要求で、秘密の計算を行った")
	}
	for _, secret := range []string{"short", aliceSecret, aliceContact} {
		requireInvalidFields(t, complete("reset-credential", secret), FieldSecret)
	}
	if w.users.accounts[aliceContact].secret != fakeHashOf(aliceSecret) || len(w.resets.byUser) != 1 {
		t.Fatal("拒否で、秘密か、申し込みが変わった")
	}
	// 拒否の後、同じ資格のまま、完了できる。
	if err := complete("reset-credential", newSecret); err != nil {
		t.Fatal(err)
	}
	requireRejection(t, complete("reset-credential", "another passphrase for tests"), InvalidSecretResetCredential)

	w.limiter.exceeded[domain.LimitSecretResetCompletionPerSource] = true
	requireRejection(t, complete("wrong-credential", "short"), RateLimited)
}

// SC-05、SC-21: 資格を確かめた後に、申し込みが使えなくなった場合(同時の完了、連絡先の置き換え)は、資格が無効である
// 場合と同じ拒否である。秘密は、置き換わらない。
func TestCompleteSecretReset_ConsumedAfterCheck(t *testing.T) {
	w := newWorld()
	w.placeAliceReset("reset-credential")
	w.store.beforeAccountTx = func() { delete(w.resets.byUser, alice.ID) }

	requireRejection(t, w.secretResetCompleter().Complete(context.Background(), CompleteSecretResetInput{Credential: "reset-credential", Secret: newSecret, Source: source}), InvalidSecretResetCredential)
	if w.users.accounts[aliceContact].secret != fakeHashOf(aliceSecret) {
		t.Fatal("秘密が、置き換わった")
	}
}

// ADR-044 の Consequences: 確定の後に、ログインの計数を戻せなかった場合も、完了とする。手順の名前で記録する。
func TestCompleteSecretReset_ResetFailureAfterCommit(t *testing.T) {
	w := newWorld()
	w.placeAliceReset("reset-credential")
	w.store.beforeAccountTx = func() { w.limiter.err = errBoom }

	if err := w.secretResetCompleter().Complete(context.Background(), CompleteSecretResetInput{Credential: "reset-credential", Secret: newSecret, Source: source}); err != nil {
		t.Fatal(err)
	}
	requireEvents(t, w.events, domain.EventOperationFailed, domain.EventSecretResetCompleted)
	if e := w.events.events[0]; e.Operation != "reset login failures" || e.UserID != alice.ID {
		t.Fatalf("記録の項目が違う: %+v", e)
	}
}

// ---- 確かめ直しと、秘密の変更 ----

// SC-10、SC-11: 秘密の変更は、確かめ直しの後に、秘密を置き換え、操作したログイン状態を除く、すべてを無効にする。
// 確かめ直しの計数は、成功で、0に戻る。
func TestChangeSecret_Completes(t *testing.T) {
	w := newWorld().loginAll()
	w.sessions.byCredential["alice-other"] = domain.Session{ID: "alice-other-session", UserID: alice.ID, ExpiresAt: testNow.Add(domain.SessionLifetime)}

	err := w.secretChanger().Change(context.Background(), ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: newSecret})
	if err != nil {
		t.Fatal(err)
	}

	if got := w.users.accounts[aliceContact].secret; got != fakeHashOf(newSecret) {
		t.Fatalf("秘密が、置き換わっていない: %q", got)
	}
	if _, found := w.sessions.byCredential[as("alice").Credential]; !found {
		t.Fatal("操作したログイン状態を、無効にした")
	}
	if _, found := w.sessions.byCredential["alice-other"]; found {
		t.Fatal("他のログイン状態が、残った")
	}
	if !reflect.DeepEqual(w.connections.closedSessions, []domain.SessionID{"alice-other-session"}) {
		t.Fatalf("閉じた接続が違う: %v", w.connections.closedSessions)
	}
	limit := w.rules.ReauthenticationFailureByUser(alice.ID)
	if !reflect.DeepEqual(w.limiter.admitted, []domain.Limit{limit}) || !reflect.DeepEqual(w.limiter.reset, []domain.Limit{limit}) {
		t.Fatalf("確かめ直しの計数が違う: %+v, %+v", w.limiter.admitted, w.limiter.reset)
	}
	if want := []string{"SerializeReplacements", "ConfirmSession", "ConfirmSecret", "ReplaceSecret", "RevokeSessions"}; !reflect.DeepEqual(w.store.calls, want) {
		t.Fatalf("トランザクションの中の操作が違う: %v", w.store.calls)
	}
	requireEvents(t, w.events, domain.EventSecretChanged)
}

// SC-12、SC-13、SC-14: 拒否の順は、ログイン状態、形式、確かめ直しの上限、照合、新しい秘密の規則である。照合の失敗の
// 応答は、新しい秘密の内容に依らない。規則を満たさない、現在の秘密も、照合の失敗である。
func TestChangeSecret_Rejections(t *testing.T) {
	ctx := context.Background()
	w := newWorld().loginAll()
	change := func(actor Actor, current, secret string) error {
		return w.secretChanger().Change(ctx, ChangeSecretInput{Actor: actor, Source: source, CurrentSecret: current, Secret: secret})
	}

	requireRejection(t, change(as("nobody"), aliceSecret, newSecret), Unauthenticated)
	requireRejection(t, w.secretChanger().Change(ctx, ChangeSecretInput{Actor: as("alice"), Source: source, Malformed: true}), InvalidInput)
	for _, current := range []string{"wrong passphrase for tests", "", "short"} {
		for _, secret := range []string{"short", newSecret, current, aliceSecret} {
			requireRejection(t, change(as("alice"), current, secret), CurrentSecretMismatch)
		}
	}
	if got := w.events.count(domain.EventReauthenticationFailed); got != 12 {
		t.Fatalf("確かめ直しの失敗の記録の数が違う: %d", got)
	}
	if len(w.limiter.reset) != 0 {
		t.Fatal("失敗で、計数を戻した")
	}
	for _, secret := range []string{"short", aliceSecret, aliceContact} {
		requireInvalidFields(t, change(as("alice"), aliceSecret, secret), FieldSecret)
	}
	if w.users.accounts[aliceContact].secret != fakeHashOf(aliceSecret) {
		t.Fatal("拒否で、秘密が変わった")
	}

	// 上限に達している間は、照合を行わずに、正しい秘密でも拒否する。
	w.limiter.exceeded[domain.LimitReauthenticationFailurePerUser] = true
	verifies := w.hasher.verifies
	requireRejection(t, change(as("alice"), aliceSecret, newSecret), RateLimited)
	if w.hasher.verifies != verifies {
		t.Fatal("上限に達している間に、照合した")
	}
}

// SC-08、ADR-044: 確かめた後に、操作したログイン状態が無効になっていれば、認証の拒否である。保管した秘密が、確かめ直しに
// 使った値でなくなっていれば、現在の秘密が違う拒否であり、確かめ直しの失敗には、数えない。どちらも、置き換えない。
func TestChangeSecret_PremiseBrokenInTransaction(t *testing.T) {
	t.Run("ログイン状態", func(t *testing.T) {
		w := newWorld().loginAll()
		w.store.beforeAccountTx = func() { delete(w.sessions.byCredential, as("alice").Credential) }

		requireRejection(t, w.secretChanger().Change(context.Background(), ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: newSecret}), Unauthenticated)
		if w.users.accounts[aliceContact].secret != fakeHashOf(aliceSecret) {
			t.Fatal("置き換えた")
		}
		requireEvents(t, w.events, domain.EventAuthenticationRejected)
	})
	t.Run("秘密", func(t *testing.T) {
		w := newWorld().loginAll()
		w.store.beforeAccountTx = func() {
			account := w.users.accounts[aliceContact]
			account.secret = fakeHashOf("replaced by reset")
			w.users.accounts[aliceContact] = account
		}

		requireRejection(t, w.secretChanger().Change(context.Background(), ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: newSecret}), CurrentSecretMismatch)
		if w.users.accounts[aliceContact].secret != fakeHashOf("replaced by reset") {
			t.Fatal("置き換えた")
		}
		requireEvents(t, w.events)
	})
}

// SC-06、SC-13: 本人の識別名と同じ秘密(大文字と小文字だけが異なるものを含む)は、再設定の完了でも、秘密の変更でも、
// 規則を満たさない。識別名は、長さの規則を満たす秘密になりうる、15文字以上のものを使う。他の利用者の識別名と
// 同じ秘密は、受け付ける(比べるのは、本人の識別名である)。
func TestNewSecret_SameAsOwnHandleIsRejected(t *testing.T) {
	const longHandle = "Alice_Long_Handle_15" // 20文字
	const otherHandle = "Other_Long_Handle_15"
	ctx := context.Background()
	withLongHandle := func() *world {
		w := newWorld().loginAll()
		account := w.users.accounts[aliceContact]
		account.user = testUser(string(alice.ID), longHandle, "Alice")
		w.users.accounts[aliceContact] = account
		return w
	}

	for _, secret := range []string{longHandle, "alice_long_handle_15", "ALICE_LONG_HANDLE_15"} {
		w := withLongHandle()
		w.placeAliceReset("reset-credential")
		requireInvalidFields(t, w.secretResetCompleter().Complete(ctx, CompleteSecretResetInput{Credential: "reset-credential", Secret: secret, Source: source}), FieldSecret)
		requireInvalidFields(t, w.secretChanger().Change(ctx, ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: secret}), FieldSecret)
		if w.users.accounts[aliceContact].secret != fakeHashOf(aliceSecret) {
			t.Fatalf("拒否で、秘密が変わった: %q", secret)
		}
	}

	w := withLongHandle()
	w.placeAliceReset("reset-credential")
	if err := w.secretResetCompleter().Complete(ctx, CompleteSecretResetInput{Credential: "reset-credential", Secret: otherHandle, Source: source}); err != nil {
		t.Fatalf("他の識別名と同じ秘密での、再設定の完了が、拒否された: %v", err)
	}
	w = withLongHandle()
	if err := w.secretChanger().Change(ctx, ChangeSecretInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Secret: otherHandle}); err != nil {
		t.Fatalf("他の識別名と同じ秘密での、秘密の変更が、拒否された: %v", err)
	}
}

// ---- 本人の連絡先 ----

// SC-23: 本人の、現在の連絡先を返す。確認を待っている連絡先は、返さない。
func TestReadOwnContact(t *testing.T) {
	w := newWorld().loginAll()
	w.putAliceChange("change", "pending@example.com")

	out, err := w.ownContactReader().Read(context.Background(), ReadOwnContactInput{Actor: as("alice"), Source: source})
	if err != nil || out.Contact != aliceContact {
		t.Fatalf("連絡先が違う: %+v, %v", out, err)
	}
	_, err = w.ownContactReader().Read(context.Background(), ReadOwnContactInput{Actor: as("nobody"), Source: source})
	requireRejection(t, err, Unauthenticated)
}

// ---- 連絡先の変更の申し込み ----

// SC-15、SC-17、ADR-043: 受け付けは、新しい連絡先から、利用者を調べない。以前の申し込みを消してから、預ける。
func TestRequestContactChange_Accepts(t *testing.T) {
	for _, contact := range []string{"alice-new@example.com", bobContact} {
		t.Run(contact, func(t *testing.T) {
			w := newWorld().loginAll()
			w.putAliceChange("previous", "previous@example.com")

			err := w.contactChangeRequester().Request(context.Background(), RequestContactChangeInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Contact: contact, DisplayLanguage: "en"})
			if err != nil {
				t.Fatal(err)
			}

			if _, found := w.changes.byUser[alice.ID]; found {
				t.Fatal("以前の申し込みが、残った")
			}
			want := []domain.PendingNotice{{Kind: domain.NoticeContactChange, Contact: domain.RestoreContact(contact), UserID: alice.ID, Language: domain.DisplayLanguageEnglish, AcceptedAt: testNow, Source: source}}
			if !reflect.DeepEqual(w.pending.held, want) {
				t.Fatalf("預けたものが違う: %+v", w.pending.held)
			}
			if want := []string{"changes.Discard"}; !reflect.DeepEqual(w.log.calls, want) {
				t.Fatalf("呼んだ操作が違う: %v", w.log.calls)
			}
			normalized := domain.RestoreContact(contact)
			limits := []domain.Limit{w.rules.ReauthenticationFailureByUser(alice.ID), w.rules.ContactChangeRequestByUser(alice.ID), w.rules.ContactChangeRequestByContact(normalized)}
			if !reflect.DeepEqual(w.limiter.admitted, limits) {
				t.Fatalf("数えたものが違う: %+v", w.limiter.admitted)
			}
			requireEvents(t, w.events, domain.EventContactChangeRequested)
		})
	}
}

// SC-22: 拒否の順は、ログイン状態、形式、確かめ直しの上限、照合、連絡先の規則、変更がない、上限である。照合の失敗の
// 応答は、新しい連絡先の内容に依らない。大文字と小文字、前後の空白だけが異なる連絡先は、変更がない。
func TestRequestContactChange_Rejections(t *testing.T) {
	ctx := context.Background()
	w := newWorld().loginAll()
	w.putAliceChange("previous", "previous@example.com")
	request := func(current, contact string) error {
		return w.contactChangeRequester().Request(ctx, RequestContactChangeInput{Actor: as("alice"), Source: source, CurrentSecret: current, Contact: contact})
	}

	requireRejection(t, w.contactChangeRequester().Request(ctx, RequestContactChangeInput{Actor: as("nobody"), Source: source}), Unauthenticated)
	requireRejection(t, w.contactChangeRequester().Request(ctx, RequestContactChangeInput{Actor: as("alice"), Source: source, Malformed: true}), InvalidInput)
	for _, contact := range []string{"not-a-contact", aliceContact, bobContact, "new@example.com"} {
		requireRejection(t, request("wrong passphrase for tests", contact), CurrentSecretMismatch)
	}
	requireInvalidFields(t, request(aliceSecret, "not-a-contact"), FieldContact)
	for _, contact := range []string{aliceContact, " ALICE@example.com "} {
		requireRejection(t, request(aliceSecret, contact), ContactUnchanged)
	}
	w.limiter.exceeded[domain.LimitContactChangeRequestPerContact] = true
	requireRejection(t, request(aliceSecret, "new@example.com"), RateLimited)

	if len(w.pending.held) != 0 || len(w.changes.discarded) != 0 {
		t.Fatal("拒否で、預けたか、以前の申し込みを消した")
	}
	if got := w.limiter.admittedOf(domain.LimitContactChangeRequestPerUser); len(got) != 0 {
		t.Fatalf("拒否した申し込みを、数えた: %v", got)
	}
}

// ADR-043: 預けられなかった場合は、完了できなかったことを返す。以前の申し込みは、消えたままである。
func TestRequestContactChange_QueueFull(t *testing.T) {
	w := newWorld().loginAll()
	w.putAliceChange("previous", "previous@example.com")
	w.pending.capacity = 0

	requireFailure(t, w.contactChangeRequester().Request(context.Background(), RequestContactChangeInput{Actor: as("alice"), Source: source, CurrentSecret: aliceSecret, Contact: "new@example.com"}))
	if _, found := w.changes.byUser[alice.ID]; found {
		t.Fatal("以前の申し込みが、残った")
	}
}

// ---- 連絡先の変更の完了 ----

// SC-15、SC-21: 完了は、連絡先を置き換え、再設定の申し込みを消す。ログイン状態は、変えない。
func TestCompleteContactChange_Completes(t *testing.T) {
	w := newWorld().loginAll()
	w.putAliceChange("change", "alice-new@example.com")
	w.placeAliceReset("reset")

	if err := w.contactChangeCompleter().Complete(context.Background(), CompleteContactChangeInput{Actor: as("alice"), Source: source, Credential: "change"}); err != nil {
		t.Fatal(err)
	}
	if w.users.contactOf(alice.ID) != "alice-new@example.com" {
		t.Fatal("連絡先が、置き換わっていない")
	}
	if len(w.resets.byUser) != 0 || len(w.changes.byUser) != 0 {
		t.Fatal("申し込みが、残った")
	}
	if _, found := w.sessions.byCredential[as("alice").Credential]; !found || len(w.connections.closedSessions) != 0 {
		t.Fatal("ログイン状態を、変えた")
	}
	if want := []string{"SerializeReplacements", "ConfirmSession", "ConsumeContactChange", "ReplaceContact", "DiscardSecretResets"}; !reflect.DeepEqual(w.store.calls, want) {
		t.Fatalf("トランザクションの中の操作が違う: %v", w.store.calls)
	}
	requireEvents(t, w.events, domain.EventContactChanged)
}

// SC-16、SC-19、SC-20: 別の利用者の資格、正しくない資格、完了の時点で登録済みの連絡先は、どれも、資格が無効である
// 拒否である。認証の拒否としては、記録しない。登録済みの連絡先では、申し込みは、使用済みにならない。
func TestCompleteContactChange_Rejections(t *testing.T) {
	ctx := context.Background()
	w := newWorld().loginAll()
	w.putAliceChange("alice-change", "new@example.com")
	complete := func(actor Actor, credential string) error {
		return w.contactChangeCompleter().Complete(ctx, CompleteContactChangeInput{Actor: actor, Source: source, Credential: credential})
	}

	requireRejection(t, complete(as("bob"), "alice-change"), InvalidContactChangeCredential)
	requireRejection(t, complete(as("alice"), "wrong"), InvalidContactChangeCredential)
	requireEvents(t, w.events)
	requireRejection(t, complete(as("nobody"), "alice-change"), Unauthenticated)

	w.putAliceChange("to-bob", bobContact)
	requireRejection(t, complete(as("alice"), "to-bob"), InvalidContactChangeCredential)
	if _, found := w.changes.byUser[alice.ID]; !found || w.users.contactOf(alice.ID) != aliceContact {
		t.Fatal("取り消されていない")
	}
}

// SC-08: 確かめた後に、操作したログイン状態が無効になっていれば、認証の拒否であり、置き換えない。
func TestCompleteContactChange_SessionGoneInTransaction(t *testing.T) {
	w := newWorld().loginAll()
	w.putAliceChange("change", "alice-new@example.com")
	w.store.beforeAccountTx = func() { delete(w.sessions.byCredential, as("alice").Credential) }

	requireRejection(t, w.contactChangeCompleter().Complete(context.Background(), CompleteContactChangeInput{Actor: as("alice"), Source: source, Credential: "change"}), Unauthenticated)
	if w.users.contactOf(alice.ID) != aliceContact {
		t.Fatal("置き換えた")
	}
	requireEvents(t, w.events, domain.EventAuthenticationRejected)
}
