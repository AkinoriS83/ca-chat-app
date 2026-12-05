package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// SC-10、SC-11: 現在の秘密と、正しい、新しい秘密で、秘密が置き換わる。操作したブラウザは、ログインしたまま
// (Cookie、期限、接続は、変わらない)であり、他のブラウザのログイン状態は、無効になる。操作したブラウザの接続がある
// 間、bob の端末に、alice のプレゼンスの変化は、届かない。
func TestSecretChange_Completes(t *testing.T) {
	s := presenceServer(t)
	a := presetAccounts["alice"]
	alice := s.as("alice")
	other := s.newBrowser("alice")
	bobConn := s.connect("bob")
	tab1 := s.connectAs(alice)
	tab2 := s.connectAs(alice)
	otherConn := s.connectAs(other)
	bobConn.requirePresence("alice", true)
	before := s.getSession(alice.Cookie)

	resp := s.changeSecret(alice, a.Secret, newAliceSecret)
	requireNoContent(t, resp)
	if sessionCookieOf(resp) != nil {
		t.Fatal("Cookie を変えた")
	}

	otherConn.requireSessionEnded()
	s.requireNotAuthenticated(other.Cookie)
	if after := s.getSession(alice.Cookie); string(after.Body) != string(before.Body) {
		t.Fatalf("操作したログイン状態が変わった: %s", after.Body)
	}
	// 操作したブラウザの、2つの接続は、保たれ、配信が届く。bob には、プレゼンスの変化が届かない。
	msg := s.mustSend("bob", "alice", "still connected")
	tab1.requireNext(msg)
	tab2.requireNext(msg)
	bobConn.requireNextIncludingPresence(msg)

	requireError(t, s.loginResponse(a.Contact, a.Secret, ""), http.StatusUnauthorized, "login_failed")
	s.mustLogin(a.Contact, newAliceSecret)
}

// SC-10: 秘密の変更は、操作したログイン状態の有効期限を、延ばさない。ログインから数えた期限の直前までは有効であり、
// 期限には、無効になる。
func TestSecretChange_DoesNotExtendSession(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")

	s.clock.advance(domain.SessionLifetime - time.Hour)
	requireNoContent(t, s.changeSecret(alice, a.Secret, newAliceSecret))
	s.clock.advance(time.Hour - time.Microsecond)
	s.requireAuthenticatedAs(alice, "alice")
	s.clock.advance(time.Microsecond)
	s.requireNotAuthenticated(alice.Cookie)
}

// SC-12、SC-13: 現在の秘密が違う場合は、違うことを示して拒否される。規則を満たさない、現在の秘密も、同じである。
// この応答は、新しい秘密の内容に依らない。現在の秘密が正しく、新しい秘密が規則を満たさない場合は、満たさない条件を
// 示して拒否される。どちらも、秘密と、ログイン状態は、変わらない。
func TestSecretChange_Rejections(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	other := s.newBrowser("alice")
	stored := s.storedSecret(a.Contact)

	newSecrets := []string{"short", a.Secret, newAliceSecret, "123456789012345", a.Contact}
	for _, current := range []string{"wrong passphrase for tests", "", "x"} {
		for _, secret := range newSecrets {
			requireError(t, s.changeSecret(alice, current, secret), http.StatusForbidden, "current_secret_mismatch")
		}
	}
	// 識別名と同じ秘密は、usecase のテストが確かめる(あらかじめ置く利用者の識別名は、秘密の長さの下限に満たない)。
	for _, secret := range []string{strings.Repeat("a", domain.MinSecretLength-1), strings.Repeat("a", domain.MaxSecretLength+1), "123456789012345", strings.ToUpper(a.Contact), a.Secret} {
		requireInvalidFields(t, s.changeSecret(alice, a.Secret, secret), "secret")
	}
	if s.storedSecret(a.Contact) != stored {
		t.Fatal("拒否で、秘密が変わった")
	}
	s.requireAuthenticatedAs(other, "alice")
	// 形式に合わない要求は、ログイン状態の確認の後に、invalid_input である。
	requireError(t, s.do(http.MethodPut, "/api/account/secret", alice.header(), []byte(`{"currentSecret":1}`)), http.StatusBadRequest, "invalid_input")
}

// SC-14: 確かめ直しの失敗が、上限に達すると、秘密の変更と、連絡先の変更の申し込みは、正しい秘密でも拒否される。
// 2つの操作の失敗は、合わせて数えられ、成功すると、0に戻る。拒否の間も、ほかの操作と、ログイン状態は、続く。
// ログインの上限とは、互いに影響しない。bob の確かめ直しには、影響しない。拒否の間が過ぎると、再び受け付ける。
func TestReauthentication_Limit(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.ReauthenticationFailurePerUser = domain.LimitRule{Count: 3, Window: 15 * time.Minute}
		r.LoginFailurePerContact = domain.LimitRule{Count: 3, Window: 15 * time.Minute}
	}))
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	bob := s.as("bob")
	const wrong = "wrong passphrase for tests"

	// 成功で、0に戻る。
	requireError(t, s.changeSecret(alice, wrong, newAliceSecret), http.StatusForbidden, "current_secret_mismatch")
	requireError(t, s.requestContactChange(alice, wrong, "new@example.com", ""), http.StatusForbidden, "current_secret_mismatch")
	requireNoContent(t, s.requestContactChange(alice, a.Secret, "new@example.com", ""))

	requireError(t, s.changeSecret(alice, wrong, newAliceSecret), http.StatusForbidden, "current_secret_mismatch")
	requireError(t, s.requestContactChange(alice, wrong, "new@example.com", ""), http.StatusForbidden, "current_secret_mismatch")
	requireError(t, s.changeSecret(alice, wrong, newAliceSecret), http.StatusForbidden, "current_secret_mismatch")
	requireRateLimited(t, s.changeSecret(alice, a.Secret, newAliceSecret))
	requireRateLimited(t, s.requestContactChange(alice, a.Secret, "new@example.com", ""))

	// ほかの操作と、ログイン状態は、続く。ログインは、確かめ直しの失敗に数えられない。
	if resp := s.sendFrom(alice, "bob", "hello"); resp.Status != http.StatusOK {
		t.Fatalf("送信が、拒否された: %d", resp.Status)
	}
	s.requireAuthenticatedAs(alice, "alice")
	s.mustLogin(a.Contact, a.Secret)
	// bob は、影響を受けない。
	requireNoContent(t, s.requestContactChange(bob, presetAccounts["bob"].Secret, "bob-new@example.com", ""))
	// ログインの失敗は、確かめ直しの上限に数えられない。
	for range 3 {
		requireError(t, s.loginResponse(presetAccounts["bob"].Contact, wrong, ""), http.StatusUnauthorized, "login_failed")
	}
	requireNoContent(t, s.changeSecret(bob, presetAccounts["bob"].Secret, "bob new passphrase for tests"))

	s.clock.advance(15 * time.Minute)
	requireNoContent(t, s.changeSecret(alice, a.Secret, newAliceSecret))
}
