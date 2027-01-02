package usecase

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) login(token string, contact, secret *string) (inport.LoginOutput, error) {
	return NewLogin(f.accounts, f.sessions, f.store, f.blocks, f.hasher, f.limiter, f.delivery, f.log, f.clock, f.random).
		Execute(context.Background(), inport.LoginInput{Caller: inport.Caller{Token: token, Source: testSource}, Contact: contact, Secret: secret})
}

func (f *fixture) logout(caller inport.Caller) error {
	return NewLogout(f.sessions, f.store, f.blocks, f.delivery, f.log, f.clock).Execute(context.Background(), inport.LogoutInput{Caller: caller})
}

func (f *fixture) currentUser(caller inport.Caller) (inport.ProfileOutput, error) {
	return NewCurrentUser(f.sessions, f.accounts, f.log, f.clock).Execute(context.Background(), inport.CurrentUserInput{Caller: caller})
}

// loginEvent は、ログインの出来事を作る。
func (f *fixture) loginEvent(kind outport.EventKind, actor, subject domain.UserID) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "login", Source: testSource, Actor: actor, Subject: subject}
}

var aliceProfile = inport.ProfileOutput{ID: string(alice), Handle: "alice", DisplayName: "表示名 alice"}

// AUTH-19、AUTH-23、AUTH-24: ログイン状態を与える。連絡先は、揃えてから照合する。資格は、ログインのたびに、変わる。
func TestLogin(t *testing.T) {
	f := newFixture(t)
	first, err := f.login("", ptr("ALICE@example.com"), ptr(validSecret))
	if err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindByContact", "ReplaceSession")
	if first.User != aliceProfile || !first.ExpiresAt.Equal(f.now.Add(30*24*time.Hour)) {
		t.Errorf("結果が違う: %+v", first)
	}
	if got, err := f.currentUser(inport.Caller{Token: first.Token}); err != nil || got != aliceProfile {
		t.Errorf("与えた資格で、確かめられない: %+v %v", got, err)
	}
	wantRecorded(t, f.log, f.loginEvent(outport.EventLoginSucceeded, "", alice))

	second, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	if err != nil || second.Token == first.Token {
		t.Errorf("資格が、変わらない: %v", err)
	}
	// 伴っていなければ、ほかのログイン状態を、変えない。
	if len(f.delivery.terminated) != 0 || len(f.sessions.sessions) != 5 {
		t.Errorf("ほかのログイン状態を、変えた: %v %d", f.delivery.terminated, len(f.sessions.sessions))
	}
}

// AUTH-23、AUTH-26: 伴っていたログイン状態を、利用者に依らず、無効にしてから、その口を終わらせる。
func TestLoginReplacesPrevious(t *testing.T) {
	for name, tt := range map[string]struct {
		contact string
		subject domain.UserID
		elapsed time.Duration
		actor   domain.UserID
	}{
		"同じ利用者":  {"alice@example.com", alice, 0, alice},
		"別の利用者":  {"bob@example.com", bob, 0, alice},
		"期限を過ぎた": {"alice@example.com", alice, time.Hour, ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.now = f.now.Add(tt.elapsed)
			if _, err := f.login(as(alice).Token, ptr(tt.contact), ptr(validSecret)); err != nil {
				t.Fatal(err)
			}
			wantEvents(t, f.events, "FindByContact", "FindSession", "ReplaceSession", "Terminate")
			if f.delivery.terminated[0] != sessionOf(alice) {
				t.Errorf("終わらせたログイン状態が違う: %v", f.delivery.terminated)
			}
			if _, found := f.sessions.sessions[tokenOf(alice).Hash()]; found {
				t.Errorf("以前のログイン状態が、残っている")
			}
			if _, found := f.sessions.sessions[tokenOf(bob).Hash()]; !found {
				t.Errorf("伴っていないログイン状態を、除いた")
			}
			wantRecorded(t, f.log, f.loginEvent(outport.EventLoginSucceeded, tt.actor, tt.subject))
		})
	}
}

// AUTH-20: 項目がない要求を、拒否する。長さ 0 の値は、AUTH-20 ではない。AUTH-21 より先に判定し、数えない。
func TestLoginMissingItems(t *testing.T) {
	f := newFixture(t)
	for _, in := range [][2]*string{{nil, nil}, {ptr("alice@example.com"), nil}, {nil, ptr(validSecret)}} {
		_, err := f.login("", in[0], in[1])
		wantRejection(t, err, inport.ReasonInvalidInput)
	}
	if len(f.limiter.limits) != 0 || len(f.hasher.verified) != 0 {
		t.Errorf("項目がない要求を、数えたか、照合した")
	}
	wantRecorded(t, f.log)
	_, err := f.login("", ptr(""), ptr(""))
	wantRejection(t, err, inport.ReasonLoginFailed)
}

// AUTH-22、AC-9: 照合に失敗した、どの場合も、同じ値で拒否し、照合の計算を、1回行う。伴うログイン状態は、変えない。
func TestLoginFailed(t *testing.T) {
	for name, tt := range map[string]struct {
		contact, secret string
		subject         domain.UserID
		events          []string
	}{
		"秘密が違う":         {"alice@example.com", validSecret + " ", alice, []string{"FindByContact"}},
		"利用者が居ない":       {"nobody@example.com", validSecret, "", []string{"FindByContact"}},
		"申し込みだけの連絡先":    {"applied@example.com", validSecret, "", []string{"FindByContact"}},
		"連絡先の形式が正しくない":  {"alice", validSecret, "", nil},
		"識別名でのログインは、ない": {"alice@", validSecret, "", nil},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.addApplication(t, "applied@example.com", 1)
			_, err := f.login(as(alice).Token, ptr(tt.contact), ptr(tt.secret))
			if err != error(inport.Rejection{Reason: inport.ReasonLoginFailed}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
			wantEvents(t, f.events, tt.events...)
			if len(f.hasher.verified) != 1 || (f.hasher.verified[0] == domain.StoredSecret{}) != (tt.subject == "") {
				t.Errorf("照合が違う: %d回", len(f.hasher.verified))
			}
			wantRecorded(t, f.log, f.loginEvent(outport.EventLoginFailed, "", tt.subject))
			if len(f.sessions.sessions) != 3 {
				t.Errorf("ログイン状態を、変えた")
			}
		})
	}
}

// AUTH-21: 4回の失敗に続く、正しい秘密は、通り、回数が、0 に戻る。
func TestLoginSucceedsAfterFourFailures(t *testing.T) {
	f := newFixture(t)
	for range 2 {
		for range 4 {
			_, err := f.login("", ptr("alice@example.com"), ptr("x"))
			wantRejection(t, err, inport.ReasonLoginFailed)
		}
		if _, err := f.login("", ptr("Alice@Example.com"), ptr(validSecret)); err != nil {
			t.Fatal(err)
		}
	}
}

// AUTH-21: 5回目の失敗から15分の間、正しい秘密も、照合せずに拒否する。この間の要求は、数えない。15分ちょうどで、0 に戻る。
// 連絡先に当たる利用者が居ない場合も、形式が正しくない場合も、同じである。
func TestLoginBlocked(t *testing.T) {
	for name, tt := range map[string]struct {
		contact, same string
		subject       domain.UserID
		after         inport.Reason // 制限の後の、正しい秘密での結果。0 は、成功である
	}{
		"利用者が居る":      {"alice@example.com", "ALICE@EXAMPLE.COM", alice, 0},
		"利用者が居ない":     {"nobody@example.com", "NOBODY@example.com", "", inport.ReasonLoginFailed},
		"形式が正しくない連絡先": {"not a contact", "NOT a contact", "", inport.ReasonLoginFailed},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			for i := range 5 {
				f.now = f.now.Add(time.Minute)
				_, err := f.login("", ptr(tt.contact), ptr("x"))
				if err != error(inport.Rejection{Reason: inport.ReasonLoginFailed}) {
					t.Fatalf("%d 回目: %v", i+1, err)
				}
			}
			fifth := f.now
			f.log.recorded = nil
			for _, at := range []time.Duration{0, 10 * time.Minute, 15*time.Minute - time.Nanosecond} {
				f.now = fifth.Add(at)
				_, err := f.login("", ptr(tt.same), ptr(validSecret))
				if err != error(inport.Rejection{Reason: inport.ReasonLoginBlocked}) {
					t.Fatalf("%v の後: %v", at, err)
				}
			}
			if len(f.hasher.verified) != 5 {
				t.Errorf("制限の間に、照合した: %d回", len(f.hasher.verified))
			}
			last := f.log.recorded[2]
			if last != f.loginEvent(outport.EventLoginBlocked, "", tt.subject) {
				t.Errorf("記録が違う: %+v", last)
			}
			// ほかの連絡先は、制限されない。
			if _, err := f.login("", ptr("carol@example.com"), ptr(validSecret)); err != nil {
				t.Errorf("ほかの連絡先を、制限した: %v", err)
			}
			f.now = fifth.Add(15 * time.Minute)
			_, err := f.login("", ptr(tt.contact), ptr(validSecret))
			if tt.after == 0 && err != nil || tt.after != 0 && err != error(inport.Rejection{Reason: tt.after}) {
				t.Errorf("15分の後: %v", err)
			}
		})
	}
}

// AUTH-21: 同時の要求でも、照合は、5回を超えない。
func TestConcurrentLoginAttempts(t *testing.T) {
	f := newFixture(t)
	const n = 12
	errs := make([]error, n)
	var wg sync.WaitGroup
	// 偽の実装のうち、呼び出しの記録を守らないものを通らない、形式が正しくない連絡先を使う。
	login := NewLogin(f.accounts, f.sessions, f.store, f.blocks, f.hasher, f.limiter, f.delivery, f.log, func() time.Time { return f.now }, f.random)
	for i := range n {
		wg.Go(func() {
			_, errs[i] = login.Execute(context.Background(), inport.LoginInput{Contact: ptr("x"), Secret: ptr("x")})
		})
	}
	wg.Wait()
	counts := map[error]int{}
	for _, err := range errs {
		counts[err]++
	}
	failed, blocked := counts[inport.Rejection{Reason: inport.ReasonLoginFailed}], counts[inport.Rejection{Reason: inport.ReasonLoginBlocked}]
	if len(f.hasher.verified) != 5 || failed != 5 || blocked != n-5 {
		t.Errorf("照合 %d回、失敗 %d、制限 %d", len(f.hasher.verified), failed, blocked)
	}
}

// AUTH-40、AUTH-22: 照合した後に、秘密が置き換えられていれば、照合の失敗として拒否し、失敗に数えたままにする。
func TestLoginWithReplacedSecret(t *testing.T) {
	f := newFixture(t)
	f.sessions.stale = true
	for i := range 5 {
		_, err := f.login(as(bob).Token, ptr("alice@example.com"), ptr(validSecret))
		if err != error(inport.Rejection{Reason: inport.ReasonLoginFailed}) {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}
	if len(f.sessions.sessions) != 3 || len(f.delivery.terminated) != 0 || len(f.limiter.cleared) != 0 {
		t.Errorf("作れなかったログインで、ログイン状態か、回数を変えた")
	}
	if got := f.log.recorded[0]; got != f.loginEvent(outport.EventLoginFailed, bob, alice) {
		t.Errorf("記録が違う: %+v", got)
	}
	if f.sessions.expected[0] != fakeHash(validSecret) {
		t.Errorf("照合に使った秘密を、渡していない")
	}
	f.sessions.stale = false
	_, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	wantRejection(t, err, inport.ReasonLoginBlocked)
}

// CMN-07: 処理の失敗。処理の失敗で終わった要求は、照合に成功した後のものも、数えたままである。
func TestLoginFailures(t *testing.T) {
	for name, tt := range map[string]struct {
		inject  func(f *fixture)
		actor   domain.UserID
		subject domain.UserID
	}{
		"利用者を引けない":      {func(f *fixture) { f.accounts.errs["FindByContact"] = errInjected }, "", ""},
		"照合できない":        {func(f *fixture) { f.hasher.err = errInjected }, "", alice},
		"ログイン状態を引けない":   {func(f *fixture) { f.sessions.errs["FindSession"] = errInjected }, "", alice},
		"乱数を読めない":       {func(f *fixture) { f.random.err = errInjected }, bob, alice},
		"ログイン状態を保管できない": {func(f *fixture) { f.sessions.errs["ReplaceSession"] = errInjected }, bob, alice},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tt.inject(f)
			_, err := f.login(as(bob).Token, ptr("alice@example.com"), ptr(validSecret))
			wantFailure(t, err)
			wantRecorded(t, f.log, f.loginEvent(outport.EventFailure, tt.actor, tt.subject))
			if len(f.delivery.terminated) != 0 || len(f.sessions.sessions) != 3 {
				t.Errorf("失敗した要求で、ログイン状態を変えた")
			}
		})
	}
	for name, set := range map[string]func(f *fixture, err error){
		"照合できない":        func(f *fixture, err error) { f.hasher.err = err },
		"ログイン状態を保管できない": func(f *fixture, err error) { f.sessions.errs["ReplaceSession"] = err },
	} {
		f := newFixture(t)
		set(f, errInjected)
		for range 5 {
			_, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
			wantFailure(t, err)
		}
		set(f, nil)
		if _, err := f.login("", ptr("alice@example.com"), ptr(validSecret)); err != error(inport.Rejection{Reason: inport.ReasonLoginBlocked}) {
			t.Errorf("%s: 数えたままでない: %v", name, err)
		}
	}
}

// AUTH-25、AUTH-26: 伴うログイン状態だけを、無効にしてから、その口を終わらせる。
func TestLogout(t *testing.T) {
	f := newFixture(t)
	other, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	if err != nil {
		t.Fatal(err)
	}
	f.events = nil
	if err := f.logout(as(alice)); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "DeleteSession", "Terminate")
	if len(f.delivery.terminated) != 1 || f.delivery.terminated[0] != sessionOf(alice) {
		t.Errorf("終わらせたログイン状態が違う: %v", f.delivery.terminated)
	}
	wantRejection(t, f.logout(as(alice)), inport.ReasonLoginRequired)
	if _, err := f.currentUser(inport.Caller{Token: other.Token}); err != nil {
		t.Errorf("別の端末のログイン状態を、変えた: %v", err)
	}

	f = newFixture(t)
	f.sessions.errs["DeleteSession"] = errInjected
	wantFailure(t, f.logout(as(alice)))
	wantEvents(t, f.events, "FindSession", "DeleteSession")
}

// AUTH-23: ログインしている利用者の、プロフィールを返す。
func TestCurrentUser(t *testing.T) {
	f := newFixture(t)
	if got, err := f.currentUser(as(alice)); err != nil || got != aliceProfile {
		t.Errorf("got %+v %v", got, err)
	}
	f.accounts.errs["FindByID"] = errInjected
	_, err := f.currentUser(as(alice))
	wantFailure(t, err)
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "current_user", Source: testSource, Actor: alice})

	// ログイン状態の利用者が居ないことは、処理の失敗である。
	f = newFixture(t)
	f.accounts.users = nil
	if _, err := f.currentUser(as(alice)); err == nil || err == error(inport.Rejection{Reason: inport.ReasonLoginRequired}) {
		t.Errorf("処理の失敗でない: %v", err)
	}
}
