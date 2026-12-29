package usecase

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

const testAppURL = "http://localhost:8080/"

func (f *fixture) apply(source string, contact *string) error {
	return f.applyIn(nil, source, contact)
}

// applyIn は、表示言語を添えて、申し込む。
func (f *fixture) applyIn(language *string, source string, contact *string) error {
	u := NewApplyRegistration(f.accounts, f.notifier, f.limiter, f.log, f.clock, f.random, testAppURL)
	return u.Execute(context.Background(), inport.ApplyRegistrationInput{
		Caller: inport.Caller{Source: source}, Contact: contact, Language: language,
	})
}

// addUser は、登録済みの利用者を加える。
func (f *fixture) addUser(t *testing.T, contact string, id domain.UserID, secret string) {
	t.Helper()
	f.accounts.users = append(f.accounts.users, account{
		contact: contact,
		user: domain.User{
			ID: id, Handle: domain.RestoreHandle(handleOf(id)), DisplayName: domain.RestoreDisplayName("表示名 " + handleOf(id)),
		},
		secret: fakeHash(secret),
	})
}

// AUTH-08〜10: 申し込みを保管してから、確認の案内を送る。案内には、保管した期限と、資格を含む行き先を渡す。
func TestApplyRegistration(t *testing.T) {
	f := newFixture(t)
	if err := f.apply(testSource, ptr("New@Example.com")); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindByContact", "SaveApplication", "SendConfirmation")
	token := newToken(t, 1)
	app, found := f.accounts.applications[token.Hash()]
	if !found || app.Contact.String() != "new@example.com" || !app.ExpiresAt.Equal(f.now.Add(24*time.Hour)) {
		t.Errorf("保管した申し込みが違う: %+v %v", app, found)
	}
	sent := f.notifier.sent[0]
	if sent.to != "new@example.com" || sent.link != "http://localhost:8080/#confirm="+token.Reveal() ||
		!sent.sentAt.Equal(f.now) || !sent.expiresAt.Equal(app.ExpiresAt) {
		t.Errorf("案内が違う: %+v", sent)
	}
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log)

	// 再びの申し込みは、異なる資格を作り、先の資格を、使えなくする。
	if err := f.apply(testSource, ptr("new@example.com")); err != nil {
		t.Fatal(err)
	}
	if _, found := f.accounts.applications[token.Hash()]; found || len(f.accounts.applications) != 1 {
		t.Errorf("先の資格が、使えるままである")
	}
}

// AUTH-08、AUTH-09: 登録済みの連絡先では、申し込みを作らず、登録済みの案内だけを送る。結果は、登録済みでない場合と、同じである。
func TestApplyRegistrationAlreadyRegistered(t *testing.T) {
	f := newFixture(t)
	if err := f.apply(testSource, ptr("ALICE@example.com")); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindByContact", "SendAlreadyRegistered")
	if sent := f.notifier.sent[0]; sent.to != "alice@example.com" || !sent.sentAt.Equal(f.now) {
		t.Errorf("案内が違う: %+v", sent)
	}
}

// LNG-07: 2つの案内の、どちらも、添えられた表示言語から決めた言語で送る。添えられた値は、記録に渡さない。
func TestApplyRegistrationLanguage(t *testing.T) {
	for name, tt := range map[string]struct {
		language *string
		want     domain.Language
	}{
		"日本語": {ptr("ja"), domain.Japanese()}, "英語": {ptr("en"), domain.English()},
		"ない": {nil, domain.English()}, "対応しない": {ptr("fr"), domain.English()},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			for _, contact := range []string{"new@example.com", "alice@example.com"} {
				if err := f.applyIn(tt.language, testSource, ptr(contact)); err != nil {
					t.Fatal(err)
				}
			}
			wantEvents(t, f.events, "FindByContact", "SaveApplication", "SendConfirmation", "FindByContact", "SendAlreadyRegistered")
			for _, sent := range f.notifier.sent {
				if sent.lang != tt.want {
					t.Errorf("%sの案内の言語が違う: %+v", sent.kind, sent.lang)
				}
			}
			wantRecorded(t, f.log)
		})
	}
}

// AUTH-12: 連絡先がない要求と、形式が正しくない要求を、拒否する。頻度の上限には、数えない(AUTH-13 より先である)。
func TestApplyRegistrationInvalidContact(t *testing.T) {
	for name, contact := range map[string]*string{"ない": nil, "空": ptr(""), "形式が正しくない": ptr("a@b")} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantRejection(t, f.apply(testSource, contact), inport.ReasonInvalidInput)
			wantEvents(t, f.events)
			if len(f.limiter.limits) != 0 {
				t.Errorf("頻度の上限に、数えた: %+v", f.limiter.limits)
			}
			wantRecorded(t, f.log)
		})
	}
}

// AUTH-13、CMN-11: 宛先の連絡先ごとに、1時間に3回まで。連絡先は、揃えた後の値で数える。1回目から1時間ちょうどで、受け付ける。
func TestApplyRegistrationLimitByContact(t *testing.T) {
	f := newFixture(t)
	first := f.now
	for i, contact := range []string{"new@example.com", "NEW@example.com", "new@Example.com"} {
		f.now = first.Add(time.Duration(i) * time.Minute)
		if err := f.apply(testSource, ptr(contact)); err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	// 送信元に依らない。
	wantRejection(t, f.apply("192.0.2.2", ptr("new@example.com")), inport.ReasonRateLimited)
	if len(f.notifier.sent) != 3 {
		t.Errorf("拒否した申し込みで、案内を送った: %d", len(f.notifier.sent))
	}
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "apply_registration", Source: "192.0.2.2"})
	// ほかの連絡先は、数が分かれる。
	if err := f.apply(testSource, ptr("other@example.com")); err != nil {
		t.Errorf("ほかの連絡先を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if err := f.apply(testSource, ptr("new@example.com")); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
	// 数える単位に、連絡先そのものを、使わない(PRV-1)。
	for _, limit := range f.limiter.limits {
		if strings.Contains(limit.Key, "@") {
			t.Errorf("単位に、連絡先が含まれている: %q", limit.Key)
		}
	}
}

// AUTH-13、CMN-11: 送信元ごとに、1時間に20回まで。1回目から1時間ちょうどで、受け付ける。
// 送信元の上限で拒否した申し込みは、連絡先にも、数えない。
func TestApplyRegistrationLimitBySource(t *testing.T) {
	f := newFixture(t)
	first := f.now
	contact := func(i int) *string { return ptr(strings.Repeat("a", i+1) + "@example.com") }
	for i := range 20 {
		if err := f.apply(testSource, contact(i)); err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	// 連絡先の上限と、同じ回数だけ、拒否させる。
	for range 3 {
		wantRejection(t, f.apply(testSource, contact(20)), inport.ReasonRateLimited)
	}
	if err := f.apply("192.0.2.2", contact(20)); err != nil {
		t.Errorf("ほかの送信元を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.apply(testSource, contact(21)), inport.ReasonRateLimited)
	f.now = first.Add(time.Hour)
	if err := f.apply(testSource, contact(21)); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-11: 連絡先の上限で拒否した申し込みは、送信元にも、数えない。
func TestApplyRegistrationRejectedByContactIsNotCountedForSource(t *testing.T) {
	f := newFixture(t)
	for i := range 3 {
		if err := f.apply("192.0.2.2", ptr("new@example.com")); err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	// 送信元の上限と、同じ回数だけ、拒否させる。
	for range 20 {
		wantRejection(t, f.apply(testSource, ptr("new@example.com")), inport.ReasonRateLimited)
	}
	if err := f.apply(testSource, ptr("other@example.com")); err != nil {
		t.Errorf("拒否した申し込みを、送信元に数えた: %v", err)
	}
}

// AUTH-08、CMN-07: 案内を送れなかった場合を含む、処理の失敗。記録して、返す。
func TestApplyRegistrationFailures(t *testing.T) {
	registered := func(f *fixture) { f.addUser(t, "new@example.com", "id-new", "x") }
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		events []string
	}{
		"利用者を引けない":     {func(f *fixture) { f.accounts.errs["FindByContact"] = errInjected }, []string{"FindByContact"}},
		"乱数を読めない":      {func(f *fixture) { f.random.err = errInjected }, []string{"FindByContact"}},
		"保管できない":       {func(f *fixture) { f.accounts.errs["SaveApplication"] = errInjected }, []string{"FindByContact", "SaveApplication"}},
		"確認の案内を送れない":   {func(f *fixture) { f.notifier.err = errInjected }, []string{"FindByContact", "SaveApplication", "SendConfirmation"}},
		"登録済みの案内を送れない": {func(f *fixture) { registered(f); f.notifier.err = errInjected }, []string{"FindByContact", "SendAlreadyRegistered"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tt.inject(f)
			wantFailure(t, f.apply(testSource, ptr("new@example.com")))
			wantEvents(t, f.events, tt.events...)
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "apply_registration", Source: testSource})
		})
	}
}
