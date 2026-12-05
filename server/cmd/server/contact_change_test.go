package main

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

const aliceNewContact = "alice-new@example.com"

// SC-15、SC-23: 申し込むと、新しい連絡先にだけ、案内が1通届く。確認を完了するまでは、以前の連絡先で、ログインと
// 再設定ができ、示される連絡先も、以前のままである。完了すると、連絡先が置き換わり、ログイン状態は、どれも有効な
// ままである。新しい連絡先でログインと再設定ができ、以前の連絡先では、できない。
func TestContactChange_Completes(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	other := s.newBrowser("alice")
	s.requireOwnContact(alice, a.Contact)

	resp := s.requestContactChange(alice, a.Secret, " Alice-New@Example.com ", "")
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		t.Fatalf("申し込みの応答が違う: %d %s", resp.Status, resp.Body)
	}
	s.dispatch()
	if n := s.noticesOf(contactChangeNotice, aliceNewContact); n != 1 || len(s.notices.to(a.Contact)) != 0 {
		t.Fatalf("案内の宛先が違う: %+v", s.notices.all())
	}
	credential := s.latestNotice(contactChangeNotice, aliceNewContact).Credential
	s.requireOwnContact(alice, a.Contact)
	s.mustLogin(a.Contact, a.Secret)
	requireError(t, s.loginResponse(aliceNewContact, a.Secret, ""), http.StatusUnauthorized, "login_failed")

	requireNoContent(t, s.completeContactChange(alice, credential))

	s.requireOwnContact(alice, aliceNewContact)
	s.requireOwnContact(other, aliceNewContact)
	s.requireAuthenticatedAs(other, "alice")
	s.mustLogin(aliceNewContact, a.Secret)
	requireError(t, s.loginResponse(a.Contact, a.Secret, ""), http.StatusUnauthorized, "login_failed")
	requireNoContent(t, s.requestReset(a.Contact, ""))
	requireNoContent(t, s.requestReset(aliceNewContact, ""))
	s.dispatch()
	if s.noticesOf(secretResetNotice, a.Contact) != 0 || s.noticesOf(secretResetNotice, aliceNewContact) != 1 {
		t.Fatal("再設定の案内の宛先が違う")
	}
}

// SC-16: 確認の完了は、申し込んだ利用者としてログインしている場合にだけ行える。ログイン状態のない要求は、認証の
// 拒否である。bob としての完了は、資格が無効である場合と同じ応答であり、認証の拒否として記録されない。
// 申し込みの後に、秘密を変更しても、再設定しても、同じ案内で、完了できる。GET の要求では、置き換わらない。
func TestContactChange_OnlyRequesterCanComplete(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	bob := s.as("bob")
	credential := s.mustChangeCredential(alice, a.Secret, aliceNewContact)

	requireError(t, s.completeContactChange(&browser{}, credential), http.StatusUnauthorized, "unauthenticated")
	rejectedBefore := len(s.eventsOf("authentication_rejected"))
	requireError(t, s.completeContactChange(bob, credential), http.StatusBadRequest, "invalid_contact_change_credential")
	if len(s.eventsOf("authentication_rejected")) != rejectedBefore {
		t.Fatal("認証の拒否として、記録された")
	}
	s.requireOwnContact(bob, presetAccounts["bob"].Contact)
	if resp := s.do(http.MethodGet, "/api/contact-changes/completion", alice.header(), nil); resp.Status == http.StatusNoContent {
		t.Fatal("GET で、完了した")
	}

	// 申し込みの後の、秘密の変更と、再設定。
	requireNoContent(t, s.changeSecret(alice, a.Secret, newAliceSecret))
	requireNoContent(t, s.completeReset(s.mustResetCredential(a.Contact), "alice reset passphrase for tests"))
	again := s.mustLogin(a.Contact, "alice reset passphrase for tests")
	s.requireOwnContact(again, a.Contact)
	requireNoContent(t, s.completeContactChange(again, credential))
	s.requireOwnContact(again, aliceNewContact)
}

// SC-17: 新しい連絡先が、bob の連絡先として登録済みである場合、応答は、同じであり、案内は、どの連絡先にも届かない。
// 先に、別の連絡先への変更を申し込んでいた場合、その案内では、完了できなくなる。登録を完了していない申し込みの
// 連絡先には、案内が届く。
func TestContactChange_RegisteredContactLooksTheSame(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	b := s.ensurePreset("bob")
	alice := s.as("alice")
	earlier := s.mustChangeCredential(alice, a.Secret, aliceNewContact)

	resp := s.requestContactChange(alice, a.Secret, b.Contact, "ja")
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		t.Fatalf("応答が違う: %d %s", resp.Status, resp.Body)
	}
	s.dispatch()
	if n := len(s.notices.to(b.Contact)); n != 0 {
		t.Fatal("登録済みの連絡先に、案内が届いた")
	}
	requireError(t, s.completeContactChange(alice, earlier), http.StatusBadRequest, "invalid_contact_change_credential")
	s.requireOwnContact(alice, a.Contact)

	s.mustRequestSignup("pending@example.com", "pending@example.com")
	requireNoContent(t, s.completeContactChange(alice, s.mustChangeCredential(alice, a.Secret, "pending@example.com")))
}

// SC-03、SC-28: 変更の案内を引き渡せなかった場合も、申し込みの応答は、引き渡せた場合と同じである。出来事が記録される。
// 引き渡せなかった申し込みも、以前の申し込みの案内を、使えなくする。
func TestContactChange_NoticeFailureLooksTheSame(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	earlier := s.mustChangeCredential(alice, a.Secret, aliceNewContact)

	s.notices.setFailure(errors.New("smtp failure"))
	resp := s.requestContactChange(alice, a.Secret, "alice-other@example.com", "")
	if resp.Status != http.StatusNoContent || len(resp.Body) != 0 {
		t.Fatalf("申し込みの応答が違う: %d %s", resp.Status, resp.Body)
	}
	s.dispatch()

	if got := s.eventsOf("contact_change_notice_failed"); len(got) != 1 || got[0]["user_id"] != a.ID || got[0]["source"] != "127.0.0.1" {
		t.Fatalf("記録が違う: %v", got)
	}
	failed := s.eventsOf("operation_failed")
	if len(failed) != 1 || failed[0]["operation"] != "send contact change notice" {
		t.Fatalf("記録が違う: %v", failed)
	}
	if n := len(s.notices.to("alice-other@example.com")); n != 0 {
		t.Fatalf("引き渡せなかった案内が、届いた: %d", n)
	}
	requireError(t, s.completeContactChange(alice, earlier), http.StatusBadRequest, "invalid_contact_change_credential")
	s.requireOwnContact(alice, a.Contact)
}

// SC-18、SC-19: 再び申し込むと(同じ連絡先と、別の連絡先)、以前の案内では、完了できない。変更の資格は、有効期限の
// 直前には使え、期限には使えない。使用済み、正しくない資格も、同じ応答である。同時の完了は、1つである。
func TestContactChange_CredentialValidity(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")

	for _, second := range []string{aliceNewContact, "alice-other@example.com"} {
		first := s.mustChangeCredential(alice, a.Secret, aliceNewContact)
		s.mustChangeCredential(alice, a.Secret, second)
		requireError(t, s.completeContactChange(alice, first), http.StatusBadRequest, "invalid_contact_change_credential")
	}

	// 新しい案内では、完了できる(下の、同時の完了が確かめる)。期限には、使えない。
	credential := s.mustChangeCredential(alice, a.Secret, aliceNewContact)
	s.clock.advance(domain.ContactChangeLifetime)
	requireError(t, s.completeContactChange(alice, credential), http.StatusBadRequest, "invalid_contact_change_credential")
	requireError(t, s.completeContactChange(alice, "not-a-credential"), http.StatusBadRequest, "invalid_contact_change_credential")
	// ログイン状態は、時刻を進めた後に、作り直す。
	alice = s.mustLogin(a.Contact, a.Secret)

	credential = s.mustChangeCredential(alice, a.Secret, aliceNewContact)
	s.clock.advance(domain.ContactChangeLifetime - time.Microsecond)
	const n = 6
	var wg sync.WaitGroup
	statuses := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = s.completeContactChange(alice, credential).Status
		}()
	}
	wg.Wait()
	completed := 0
	for _, status := range statuses {
		if status == http.StatusNoContent {
			completed++
		} else if status != http.StatusBadRequest {
			t.Fatalf("応答が違う: %d", status)
		}
	}
	if completed != 1 {
		t.Fatalf("完了した数が違う: %d", completed)
	}
	requireError(t, s.completeContactChange(alice, credential), http.StatusBadRequest, "invalid_contact_change_credential")
}

// SC-20: 申し込みの後に、新しい連絡先が、登録済みになった場合(登録の完了、carol の変更の完了)、alice の完了は、
// 資格が無効である場合と同じ応答である。alice が置き換えた連絡先での、登録の完了は、UC-01 E3 と同じ応答である。
// 同じ連絡先を、2人の連絡先とする完了が、同時に行われた場合、完了するのは、1つである。
func TestContactChange_ContactTakenAfterRequest(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	c := s.ensurePreset("carol")
	alice := s.as("alice")
	carol := s.as("carol")

	// 登録の完了。
	byAlice := s.mustChangeCredential(alice, a.Secret, dave.Contact)
	s.mustRegister(dave)
	requireError(t, s.completeContactChange(alice, byAlice), http.StatusBadRequest, "invalid_contact_change_credential")

	// carol の変更の完了。
	byAlice = s.mustChangeCredential(alice, a.Secret, "shared@example.com")
	requireNoContent(t, s.completeContactChange(carol, s.mustChangeCredential(carol, c.Secret, "shared@example.com")))
	requireError(t, s.completeContactChange(alice, byAlice), http.StatusBadRequest, "invalid_contact_change_credential")

	// 置き換えた連絡先での、登録の完了。
	signup := s.mustRequestSignup("taken-later@example.com", "taken-later@example.com")
	requireNoContent(t, s.completeContactChange(alice, s.mustChangeCredential(alice, a.Secret, "taken-later@example.com")))
	requireError(t, s.completeSignup(signup, "erin", "Erin", "erin passphrase for tests"), http.StatusBadRequest, "invalid_signup_credential")

	// 同時の完了(変更どうし、変更と登録)。
	aliceCred := s.mustChangeCredential(alice, a.Secret, "race@example.com")
	carolCred := s.mustChangeCredential(carol, c.Secret, "race@example.com")
	signup = s.mustRequestSignup("race@example.com", "race@example.com")
	var wg sync.WaitGroup
	statuses := make([]int, 3)
	for i, do := range []func() response{
		func() response { return s.completeContactChange(alice, aliceCred) },
		func() response { return s.completeContactChange(carol, carolCred) },
		func() response { return s.completeSignup(signup, "frank", "Frank", "frank passphrase for tests") },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = do().Status
		}()
	}
	wg.Wait()
	completed := 0
	for _, status := range statuses {
		if status == http.StatusNoContent {
			completed++
		}
	}
	if completed != 1 {
		t.Fatalf("完了した数が違う: %v", statuses)
	}
}

// SC-21: 連絡先を置き換えると、以前の連絡先へ送った、再設定の案内では、完了できない。以前の連絡先は、他の人が、
// 登録と、変更に使える。
func TestContactChange_InvalidatesOldResetAndFreesContact(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	reset := s.mustResetCredential(a.Contact)

	requireNoContent(t, s.completeContactChange(alice, s.mustChangeCredential(alice, a.Secret, aliceNewContact)))

	requireError(t, s.completeReset(reset, newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
	if got := s.count("secret_resets"); got != 0 {
		t.Fatalf("再設定の申し込みが、残った: %d", got)
	}
	bob := s.as("bob")
	requireNoContent(t, s.completeContactChange(bob, s.mustChangeCredential(bob, presetAccounts["bob"].Secret, a.Contact)))
	s.requireOwnContact(bob, a.Contact)
}

// SC-22: 拒否の順は、確かめ直し、連絡先の規則、変更がない、上限である。現在の秘密が違う場合の応答は、新しい連絡先の
// 内容に依らない。大文字と小文字、前後の空白だけが異なる連絡先は、現在の連絡先と同じである。どれも、案内は届かず、
// 連絡先は、変わらない。
func TestContactChange_RequestRejections(t *testing.T) {
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.ContactChangeRequestPerUser = domain.LimitRule{Count: 1, Window: time.Hour}
	}))
	a := s.ensurePreset("alice")
	alice := s.as("alice")

	for _, contact := range []string{"not-a-contact", a.Contact, presetAccounts["bob"].Contact, aliceNewContact, ""} {
		requireError(t, s.requestContactChange(alice, "wrong passphrase for tests", contact, ""), http.StatusForbidden, "current_secret_mismatch")
	}
	for _, contact := range []string{"not-a-contact", "a@b", "@example.com", "alice@@example.com"} {
		requireInvalidFields(t, s.requestContactChange(alice, a.Secret, contact, ""), "contact")
	}
	for _, contact := range []string{a.Contact, " ALICE@Example.com "} {
		requireError(t, s.requestContactChange(alice, a.Secret, contact, ""), http.StatusBadRequest, "contact_unchanged")
	}
	requireNoContent(t, s.requestContactChange(alice, a.Secret, aliceNewContact, ""))
	requireRateLimited(t, s.requestContactChange(alice, a.Secret, "another@example.com", ""))
	s.dispatch()
	if n := len(s.notices.all()); n != 1 {
		t.Fatalf("拒否した申し込みに、案内が届いた: %d", n)
	}
	s.requireOwnContact(alice, a.Contact)
	requireError(t, s.do(http.MethodPost, "/api/contact-changes", alice.header(), []byte(`{"contact":"x@example.com"}`)), http.StatusBadRequest, "invalid_input")
}

// SC-23: 本人の連絡先の応答は、contact だけを持つ。確認を待っている連絡先は、含まない。
func TestOwnContact_HasOnlyCurrentContact(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	s.mustChangeCredential(alice, a.Secret, aliceNewContact)
	var out struct {
		Contact string `json:"contact"`
	}
	decodeStrict(t, s.ownContact(alice).Body, &out)
	if out.Contact != a.Contact {
		t.Fatalf("連絡先が違う: %q", out.Contact)
	}
	if resp := s.ownContact(alice); resp.Header.Get("Cache-Control") == "" {
		t.Fatal("保存しないことを示していない")
	}
}

// SC-31: 他の利用者を示す値を、本文とクエリに添えても、対象は、ログイン状態が示す利用者である。
func TestAccountOperations_TargetOnlyActor(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	b := s.ensurePreset("bob")
	alice := s.as("alice")
	bobStored := s.storedSecret(b.Contact)

	resp := s.do(http.MethodGet, "/api/account/contact?user=bob&handle=bob", alice.header(), nil)
	if resp.Status != http.StatusOK || string(resp.Body) != `{"contact":"`+a.Contact+`"}` {
		t.Fatalf("応答が違う: %s", resp.Body)
	}
	body := []byte(`{"currentSecret":"` + a.Secret + `","secret":"` + newAliceSecret + `","user":"bob","handle":"bob","userId":"` + b.ID + `"}`)
	requireNoContent(t, s.do(http.MethodPut, "/api/account/secret?user=bob", alice.header(), body))
	if s.storedSecret(b.Contact) != bobStored {
		t.Fatal("bob の秘密が変わった")
	}
	body = []byte(`{"currentSecret":"` + newAliceSecret + `","contact":"` + aliceNewContact + `","user":"bob","handle":"bob"}`)
	requireNoContent(t, s.do(http.MethodPost, "/api/contact-changes?user=bob", alice.header(), body))
	s.dispatch()
	requireNoContent(t, s.completeContactChange(alice, s.latestNotice(contactChangeNotice, aliceNewContact).Credential))
	s.requireOwnContact(s.as("bob"), b.Contact)
	s.requireOwnContact(alice, aliceNewContact)
}
