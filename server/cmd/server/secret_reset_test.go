package main

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const newAliceSecret = "alice new passphrase for tests"

// SC-01: 再設定の申し込みは、案内を1通届ける。申し込みだけでは、秘密と、ログイン状態は、変わらない。案内の資格で
// 完了すると、新しい秘密でログインでき、以前の秘密では、できない。完了では、ログイン状態は、与えられない。
func TestSecretReset_Completes(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")

	resp := s.requestReset(a.Contact, "")
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		t.Fatalf("申し込みの応答が違う: %d %s", resp.Status, resp.Body)
	}
	// 案内は、応答の後に、案内を送る手順が送る(ADR-043)。
	if n := s.noticesOf(secretResetNotice, a.Contact); n != 0 {
		t.Fatal("応答の前に、案内が送られた")
	}
	s.dispatch()
	if n := s.noticesOf(secretResetNotice, a.Contact); n != 1 {
		t.Fatalf("案内の数が違う: %d", n)
	}
	notice := s.latestNotice(secretResetNotice, a.Contact)
	if !notice.ExpiresAt.Equal(s.clock.Now().Add(domain.SecretResetLifetime)) || notice.Language != domain.DisplayLanguageEnglish {
		t.Fatalf("案内が違う: %+v", notice)
	}
	s.requireAuthenticatedAs(alice, "alice")
	s.mustLogin(a.Contact, a.Secret)

	done := s.completeReset(notice.Credential, newAliceSecret)
	requireNoContent(t, done)
	if sessionCookieOf(done) != nil {
		t.Fatal("完了の応答が、Cookie を与えた")
	}
	requireError(t, s.loginResponse(a.Contact, a.Secret, ""), http.StatusUnauthorized, "login_failed")
	s.mustLogin(a.Contact, newAliceSecret)
}

// SC-02: 登録されていない連絡先と、登録を完了していない申し込みの連絡先での申し込みの応答は、SC-01 と同じであり、
// 案内は、届かない。
func TestSecretReset_UnregisteredContactLooksTheSame(t *testing.T) {
	s := startServer(t)
	s.mustRequestSignup("pending@example.com", "pending@example.com")
	for _, contact := range []string{"nobody@example.com", "pending@example.com"} {
		resp := s.requestReset(contact, "ja")
		if resp.Status != http.StatusNoContent || len(resp.Body) != 0 || sessionCookieOf(resp) != nil {
			t.Fatalf("%s: 応答が違う: %d %s", contact, resp.Status, resp.Body)
		}
	}
	s.dispatch()
	for _, contact := range []string{"nobody@example.com", "pending@example.com"} {
		if n := s.noticesOf(secretResetNotice, contact); n != 0 {
			t.Fatalf("%s: 案内が届いた", contact)
		}
	}
	if s.count("secret_resets") != 0 {
		t.Fatal("申し込みが置かれた")
	}
}

// SC-03、SC-28: 案内を引き渡せなかった場合も、申し込みの応答は、同じである。出来事が記録される。
func TestSecretReset_NoticeFailureLooksTheSame(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	s.notices.setFailure(errors.New("smtp failure"))

	requireNoContent(t, s.requestReset(a.Contact, ""))
	s.dispatch()

	if got := s.eventsOf("secret_reset_notice_failed"); len(got) != 1 || got[0]["user_id"] != a.ID || got[0]["source"] != "127.0.0.1" {
		t.Fatalf("記録が違う: %v", got)
	}
	failed := s.eventsOf("operation_failed")
	if len(failed) != 1 || failed[0]["operation"] != "send secret reset notice" {
		t.Fatalf("記録が違う: %v", failed)
	}
}

// SC-04: 再び申し込むと、新しい案内が届く。新しい案内を送る手順の後は、以前の案内では、完了できない。手順の前は、
// 以前の案内が使える。資格が使えるかは、規則を満たさない秘密で、拒否の種類から確かめる(使用済みにしない)。
func TestSecretReset_RequestAgain(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	first := s.mustResetCredential(a.Contact)

	requireNoContent(t, s.requestReset(a.Contact, ""))
	requireInvalidFields(t, s.completeReset(first, "short"), "secret")
	s.dispatch()
	second := s.latestNotice(secretResetNotice, a.Contact).Credential
	if second == first {
		t.Fatal("新しい案内の資格が、以前と同じ")
	}
	requireError(t, s.completeReset(first, newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
	requireNoContent(t, s.completeReset(second, newAliceSecret))
}

// SC-05: 再設定の資格は、有効期限の直前には使え、期限には使えない。使用済み、正しくない資格も、同じ応答である。
// 拒否では、秘密は、変わらない。同じ資格での完了が、同時に行われた場合、完了するのは、1つである。
func TestSecretReset_CredentialValidity(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	stored := s.storedSecret(a.Contact)

	credential := s.mustResetCredential(a.Contact)
	s.clock.advance(domain.SecretResetLifetime - time.Microsecond)
	requireInvalidFields(t, s.completeReset(credential, "short"), "secret")
	s.clock.advance(time.Microsecond)
	requireError(t, s.completeReset(credential, newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
	requireError(t, s.completeReset("not-a-credential", newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
	if s.storedSecret(a.Contact) != stored {
		t.Fatal("拒否で、秘密が変わった")
	}

	credential = s.mustResetCredential(a.Contact)
	const n = 6
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = s.completeReset(credential, "alice concurrent passphrase "+string(rune('a'+i))).Status
		}()
	}
	wg.Wait()
	completed := 0
	for _, status := range statuses {
		switch status {
		case http.StatusNoContent:
			completed++
		case http.StatusBadRequest:
		default:
			t.Fatalf("応答が違う: %d", status)
		}
	}
	if completed != 1 {
		t.Fatalf("完了した数が違う: %d", completed)
	}
	requireError(t, s.completeReset(credential, newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
}

// SC-06: 規則を満たさない、新しい秘密は、満たさない条件を示して拒否され、秘密は、変わらない。拒否の後、同じ案内の
// まま、完了できる。資格が無効な要求に対する応答は、新しい秘密の内容に依らない。
func TestSecretReset_NewSecretRules(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	credential := s.mustResetCredential(a.Contact)
	stored := s.storedSecret(a.Contact)
	invalid := []string{
		strings.Repeat("a", domain.MinSecretLength-1),
		strings.Repeat("a", domain.MaxSecretLength+1),
		"123456789012345", // よく使われる秘密の一覧にある値
		strings.ToUpper(a.Contact),
		a.Secret, // 現在の秘密と同じ
	}
	for _, secret := range invalid {
		requireInvalidFields(t, s.completeReset(credential, secret), "secret")
		resp := s.completeReset("not-a-credential", secret)
		requireError(t, resp, http.StatusBadRequest, "invalid_secret_reset_credential")
	}
	if s.storedSecret(a.Contact) != stored {
		t.Fatal("拒否で、秘密が変わった")
	}
	requireNoContent(t, s.completeReset(credential, newAliceSecret))
}

// SC-07: 再設定が完了すると、alice の、すべてのブラウザのログイン状態が無効になる。接続を保っている端末は、4401 で
// 閉じられる。bob の端末には、待たずに、オフラインが届く。bob のログイン状態は、変わらない。bob としてログインして
// いるブラウザで、完了しても、同じである。
func TestSecretReset_RevokesAllSessions(t *testing.T) {
	s := presenceServer(t)
	a := presetAccounts["alice"]
	alice1 := s.as("alice")
	alice2 := s.newBrowser("alice")
	bobBrowser := s.as("bob")
	bobConn := s.connect("bob")
	aliceConn := s.connectAs(alice1)
	bobConn.requirePresence("alice", true)

	credential := s.mustResetCredential(a.Contact)
	// bob としてログインしているブラウザで、完了する。
	requireNoContent(t, s.postJSON("/api/secret-resets/completion", bobBrowser.header(), map[string]string{"secretResetCredential": credential, "secret": newAliceSecret}))

	aliceConn.requireSessionEnded()
	bobConn.requirePresence("alice", false)
	for _, b := range []*browser{alice1, alice2} {
		s.requireNotAuthenticated(b.Cookie)
		requireError(t, s.sendFrom(b, "bob", "after reset"), http.StatusUnauthorized, "unauthenticated")
		s.requireRejectedDial(b, http.StatusUnauthorized, "unauthenticated")
	}
	s.requireAuthenticatedAs(bobBrowser, "bob")
	if resp := s.sendFrom(bobBrowser, "alice", "still here"); resp.Status != http.StatusOK {
		t.Fatalf("bob の操作が、拒否された: %d", resp.Status)
	}
}

// SC-07、PS-05: 猶予の間にある接続だけを持つ alice の、再設定が完了すると、猶予を確かめる操作を待たずに、bob の端末に、
// オフラインが届く。
func TestSecretReset_DuringGraceBringsOfflineWithoutWaiting(t *testing.T) {
	s := presenceServer(t)
	a := presetAccounts["alice"]
	bobConn := s.connect("bob")
	s.closeAndWait(s.connect("alice"))
	bobConn.requirePresence("alice", true)

	requireNoContent(t, s.completeReset(s.mustResetCredential(a.Contact), newAliceSecret))
	bobConn.requirePresence("alice", false)
}

// SC-08: 無効化を完了できなかった再設定では、秘密は、以前のままである。
func TestSecretReset_FailureKeepsSecret(t *testing.T) {
	failing := &failBeforeCommit{}
	s := startServer(t, withTransactor(func(inner port.Transactor) port.Transactor {
		failing.inner = inner
		return failing
	}))
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	stored := s.storedSecret(a.Contact)
	credential := s.mustResetCredential(a.Contact)

	failing.accountErr = errors.New("commit failure")
	requireError(t, s.completeReset(credential, newAliceSecret), http.StatusInternalServerError, "internal")
	if s.storedSecret(a.Contact) != stored {
		t.Fatal("秘密が、置き換わった")
	}
	s.requireAuthenticatedAs(alice, "alice")
	failing.accountErr = nil
	requireNoContent(t, s.completeReset(credential, newAliceSecret))
}

// SC-09: ログインの、連絡先ごとの上限によって拒否されている alice は、再設定を完了すると、待たずに、新しい秘密で
// ログインできる。送信元ごとの上限による拒否は、解かれない。
func TestSecretReset_ClearsLoginLockoutForContact(t *testing.T) {
	t.Run("連絡先ごと", func(t *testing.T) {
		s := startServer(t, withLimits(func(r *domain.LimitRules) {
			r.LoginFailurePerContact = domain.LimitRule{Count: 2, Window: 15 * time.Minute}
		}))
		a := s.ensurePreset("alice")
		for range 2 {
			requireError(t, s.loginResponse(a.Contact, "wrong passphrase for tests", ""), http.StatusUnauthorized, "login_failed")
		}
		requireRateLimited(t, s.loginResponse(a.Contact, a.Secret, ""))

		requireNoContent(t, s.completeReset(s.mustResetCredential(a.Contact), newAliceSecret))
		s.mustLogin(a.Contact, newAliceSecret)
	})
	t.Run("送信元ごと", func(t *testing.T) {
		s := startServer(t, withLimits(func(r *domain.LimitRules) {
			r.LoginFailurePerSource = domain.LimitRule{Count: 2, Window: 15 * time.Minute}
		}))
		a := s.ensurePreset("alice")
		for range 2 {
			requireError(t, s.loginResponse("nobody@example.com", "wrong passphrase for tests", ""), http.StatusUnauthorized, "login_failed")
		}
		requireNoContent(t, s.completeReset(s.mustResetCredential(a.Contact), newAliceSecret))
		requireRateLimited(t, s.loginResponse(a.Contact, newAliceSecret, ""))
	})
}
