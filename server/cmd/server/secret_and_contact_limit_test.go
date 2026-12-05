package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// SC-24: 「上限」の表の各行について、上限に達するまでは受け付けられ、達した後は、上限を超えたことを示して拒否される。
// 定めた時間が過ぎると、再び受け付けられる(確かめ直しの行は、TestReauthentication_Limit)。
func TestSecretAndContactLimits(t *testing.T) {
	window := time.Hour
	rule := domain.LimitRule{Count: 2, Window: window}
	tests := []struct {
		name  string
		set   func(r *domain.LimitRules)
		setup func(s *testServer) func(i int) response
	}{
		{"再設定の申し込み/送信元", func(r *domain.LimitRules) { r.SecretResetRequestPerSource = rule }, func(s *testServer) func(int) response {
			return func(i int) response { return s.requestReset("user"+string(rune('a'+i))+"@example.com", "") }
		}},
		{"再設定の申し込み/宛先", func(r *domain.LimitRules) { r.SecretResetRequestPerContact = rule }, func(s *testServer) func(int) response {
			return func(int) response { return s.requestReset("alice@example.com", "") }
		}},
		{"再設定の完了/送信元", func(r *domain.LimitRules) { r.SecretResetCompletionPerSource = rule }, func(s *testServer) func(int) response {
			return func(int) response { return s.completeReset("not-a-credential", newAliceSecret) }
		}},
		{"連絡先の変更の申し込み/利用者", func(r *domain.LimitRules) { r.ContactChangeRequestPerUser = rule }, func(s *testServer) func(int) response {
			s.ensurePreset("alice")
			alice := s.as("alice")
			return func(i int) response {
				return s.requestContactChange(alice, presetAccounts["alice"].Secret, "new"+string(rune('a'+i))+"@example.com", "")
			}
		}},
		{"連絡先の変更の申し込み/宛先", func(r *domain.LimitRules) { r.ContactChangeRequestPerContact = rule }, func(s *testServer) func(int) response {
			s.ensurePreset("alice")
			s.ensurePreset("bob")
			alice, bob := s.as("alice"), s.as("bob")
			return func(i int) response {
				if i%2 == 0 {
					return s.requestContactChange(alice, presetAccounts["alice"].Secret, "shared@example.com", "")
				}
				return s.requestContactChange(bob, presetAccounts["bob"].Secret, "shared@example.com", "")
			}
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := startServer(t, withLimits(tt.set))
			call := tt.setup(s)
			for i := range 2 {
				if resp := call(i); resp.Status == http.StatusTooManyRequests {
					t.Fatalf("上限の前に、拒否された: %d", i)
				}
			}
			requireRateLimited(t, call(2))
			s.clock.advance(window)
			if resp := call(3); resp.Status == http.StatusTooManyRequests {
				t.Fatal("時間が過ぎた後も、拒否された")
			}
		})
	}
}

// SC-25: 宛先の連絡先ごとの上限による拒否は、連絡先が登録済みかどうかに依らない。登録、再設定、連絡先の変更の
// 申し込みは、宛先ごとに、互いに別に数えられる。
func TestPerContactLimits_AreSeparateAndIndependentOfRegistration(t *testing.T) {
	rule := domain.LimitRule{Count: 1, Window: time.Hour}
	s := startServer(t, withLimits(func(r *domain.LimitRules) {
		r.SignupRequestPerContact = rule
		r.SecretResetRequestPerContact = rule
		r.ContactChangeRequestPerContact = rule
	}))
	a := s.ensurePreset("alice")
	b := s.ensurePreset("bob")
	alice := s.as("alice")

	for _, contact := range []string{b.Contact, "nobody@example.com"} {
		requireNoContent(t, s.requestSignup(contact))
		requireNoContent(t, s.requestReset(contact, ""))
		requireNoContent(t, s.requestContactChange(alice, a.Secret, contact, ""))
		requireRateLimited(t, s.requestSignup(contact))
		requireRateLimited(t, s.requestReset(contact, ""))
		requireRateLimited(t, s.requestContactChange(alice, a.Secret, contact, ""))
	}
}

// SC-30: 期限を過ぎた、2種類の申し込みは、片付けで、保管データから消える。申し込みは、サーバーを再起動した後も、
// 完了できる。
func TestRequests_ExpiryAndRestart(t *testing.T) {
	s := startServer(t)
	a := s.ensurePreset("alice")
	alice := s.as("alice")
	s.mustResetCredential(a.Contact)
	s.mustChangeCredential(alice, a.Secret, aliceNewContact)
	if s.count("secret_resets") != 1 || s.count("contact_changes") != 1 {
		t.Fatal("申し込みが置かれていない")
	}
	s.clock.advance(domain.SecretResetLifetime)
	s.sweep()
	if s.count("secret_resets") != 0 || s.count("contact_changes") != 1 {
		t.Fatal("期限を過ぎた再設定の申し込みだけが、消えていない")
	}
	s.clock.advance(domain.ContactChangeLifetime)
	s.sweep()
	if s.count("contact_changes") != 0 {
		t.Fatal("期限を過ぎた変更の申し込みが、消えていない")
	}

	s2 := startServer(t)
	a = s2.ensurePreset("alice")
	alice = s2.as("alice")
	reset := s2.mustResetCredential(a.Contact)
	change := s2.mustChangeCredential(alice, a.Secret, aliceNewContact)
	restarted := s2.restart()
	alice = restarted.mustLogin(a.Contact, a.Secret)
	requireNoContent(t, restarted.completeContactChange(alice, change))
	requireError(t, restarted.completeReset(reset, newAliceSecret), http.StatusBadRequest, "invalid_secret_reset_credential")
	requireNoContent(t, restarted.completeReset(restarted.mustResetCredential(aliceNewContact), newAliceSecret))
}
