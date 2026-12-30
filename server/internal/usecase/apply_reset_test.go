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

func (f *fixture) newApplyReset() *ApplyReset {
	return NewApplyReset(f.accounts, f.notifier, f.limiter, f.log, f.detached, f.clock, f.random, testAppURL)
}

// applyReset は、申し込み、切り離した処理の終わりを待つ。
func (f *fixture) applyReset(source string, contact, language *string) error {
	err := f.newApplyReset().Execute(context.Background(), inport.ApplyResetInput{
		Caller: inport.Caller{Source: source}, Contact: contact, Language: language,
	})
	f.detached.Wait()
	return err
}

func (f *fixture) applyResetEvent(kind outport.EventKind) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "apply_reset", Source: testSource}
}

// AUTH-28、AUTH-29: 申し込みを保管してから、再設定の案内を送る。案内には、保管した期限と、資格を含む行き先を渡す。
// 秘密、ログイン状態、ログインの失敗の数は、変わらない。
func TestApplyReset(t *testing.T) {
	f := newFixture(t)
	for range 5 {
		_, _ = f.login("", ptr("alice@example.com"), ptr("x"))
	}
	f.events, f.log.recorded, f.nowCalls = nil, nil, 0
	if err := f.applyReset(testSource, ptr("ALICE@example.com"), ptr("ja")); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindByContact", "SaveResetApplication", "SendReset")
	token := newToken(t, 1)
	reset, found := f.accounts.resets[token.Hash()]
	if !found || reset.User != alice || !reset.ExpiresAt.Equal(f.now.Add(time.Hour)) {
		t.Errorf("保管した申し込みが違う: %+v %v", reset, found)
	}
	want := notice{
		kind: "再設定", to: "alice@example.com", link: "http://localhost:8080/#reset=" + token.Reveal(),
		lang: domain.Japanese(), sentAt: f.now, expiresAt: f.now.Add(time.Hour),
	}
	if sent := f.notifier.sent[0]; sent != want {
		t.Errorf("案内が違う: %+v", sent)
	}
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log)

	if len(f.sessions.sessions) != 3 || f.accounts.find(alice).secret != fakeHash(validSecret) {
		t.Errorf("申し込みだけで、ログイン状態か、秘密が変わった")
	}
	_, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	wantRejection(t, err, inport.ReasonLoginBlocked)

	// 再びの申し込みは、異なる資格を作り、先の資格を、使えなくする。
	if err := f.applyReset(testSource, ptr("alice@example.com"), nil); err != nil {
		t.Fatal(err)
	}
	if _, found := f.accounts.resets[token.Hash()]; found || len(f.accounts.resets) != 1 {
		t.Errorf("先の資格が、使えるままである")
	}
}

// AUTH-28: 利用者が居ない場合(登録を完了していない申し込みの連絡先を含む)も、同じ結果を返す。案内を送らず、何も保管しない。
func TestApplyResetWithoutUser(t *testing.T) {
	f := newFixture(t)
	f.addApplication(t, "applied@example.com", 9)
	for _, contact := range []string{"nobody@example.com", "applied@example.com"} {
		if err := f.applyReset(testSource, ptr(contact), nil); err != nil {
			t.Fatal(err)
		}
	}
	wantEvents(t, f.events, "FindByContact", "FindByContact")
	if len(f.accounts.resets) != 0 || len(f.accounts.applications) != 1 {
		t.Errorf("申し込みを、変えた")
	}
	wantRecorded(t, f.log)
}

// AUTH-28、AUTH-51: 利用者を引いた後に、連絡先が置き換えられ、保管されなかった場合は、案内を送らずに、同じ結果を返す。
func TestApplyResetContactReplaced(t *testing.T) {
	f := newFixture(t)
	f.accounts.resetUnsaved = true
	if err := f.applyReset(testSource, ptr("alice@example.com"), nil); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindByContact", "SaveResetApplication")
	if len(f.notifier.sent) != 0 {
		t.Errorf("案内を、送った")
	}
	wantRecorded(t, f.log)
}

// AUTH-28、AC-9: 案内を送り終えるのを、待たない。要求が中断された後も、案内は送られる。
func TestApplyResetDoesNotWait(t *testing.T) {
	f := newFixture(t)
	f.notifier.hold = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	if err := f.newApplyReset().Execute(ctx, inport.ApplyResetInput{Contact: ptr("alice@example.com")}); err != nil {
		t.Fatal(err)
	}
	cancel()
	close(f.notifier.hold)
	f.detached.Wait()
	if len(f.notifier.sent) != 1 {
		t.Errorf("中断された後に、案内が送られない")
	}
	wantRecorded(t, f.log)
}

// LNG-07: 添えられた表示言語から決めた言語で送る。
func TestApplyResetLanguage(t *testing.T) {
	for language, want := range map[string]domain.Language{"ja": domain.Japanese(), "en": domain.English(), "fr": domain.English(), "": domain.English()} {
		f := newFixture(t)
		if err := f.applyReset(testSource, ptr("alice@example.com"), ptr(language)); err != nil {
			t.Fatal(err)
		}
		if got := f.notifier.sent[0].lang; got != want {
			t.Errorf("%q の案内の言語が違う: %+v", language, got)
		}
	}
}

// AUTH-31: 連絡先がない要求と、形式が正しくない要求を、拒否する。頻度の上限には、数えない(AUTH-32 より先である)。
func TestApplyResetInvalidContact(t *testing.T) {
	for name, contact := range map[string]*string{"ない": nil, "空": ptr(""), "形式が正しくない": ptr("a@b")} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantRejection(t, f.applyReset(testSource, contact, nil), inport.ReasonInvalidInput)
			wantEvents(t, f.events)
			if len(f.limiter.limits) != 0 {
				t.Errorf("頻度の上限に、数えた: %+v", f.limiter.limits)
			}
			wantRecorded(t, f.log)
		})
	}
}

// AUTH-32、CMN-11: 宛先の連絡先ごとに、1時間に3回まで。利用者が居るかどうかに依らない。1回目から1時間ちょうどで、受け付ける。
func TestApplyResetLimitByContact(t *testing.T) {
	for _, contact := range []string{"alice@example.com", "nobody@example.com"} {
		t.Run(contact, func(t *testing.T) {
			f := newFixture(t)
			// 登録の申し込みは、別に数える。
			for range 3 {
				if err := f.apply(testSource, ptr(contact)); err != nil {
					t.Fatal(err)
				}
			}
			first := f.now
			for i, given := range []string{contact, strings.ToUpper(contact), contact} {
				f.now = first.Add(time.Duration(i) * time.Minute)
				if err := f.applyReset(testSource, ptr(given), nil); err != nil {
					t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
				}
			}
			f.now = first.Add(time.Hour - time.Nanosecond)
			// 送信元に依らない。
			wantRejection(t, f.applyReset("192.0.2.2", ptr(contact), nil), inport.ReasonRateLimited)
			event := f.applyResetEvent(outport.EventRateLimited)
			event.Source = "192.0.2.2"
			wantRecorded(t, f.log, event)
			if err := f.applyReset(testSource, ptr("bob@example.com"), nil); err != nil {
				t.Errorf("ほかの連絡先を、拒否した: %v", err)
			}
			f.now = first.Add(time.Hour)
			if err := f.applyReset(testSource, ptr(contact), nil); err != nil {
				t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
			}
			for _, limit := range f.limiter.limits {
				if strings.Contains(limit.Key, "@") {
					t.Errorf("単位に、連絡先が含まれている: %q", limit.Key)
				}
			}
		})
	}
}

// AUTH-32、CMN-11: 送信元ごとに、1時間に20回まで。1回目から1時間ちょうどで、受け付ける。登録の申し込みとは、別に数える。
func TestApplyResetLimitBySource(t *testing.T) {
	f := newFixture(t)
	first := f.now
	contact := func(i int) *string { return ptr(strings.Repeat("a", i+1) + "@example.com") }
	for i := range 20 {
		if err := f.apply(testSource, contact(i)); err != nil {
			t.Fatal(err)
		}
		if err := f.applyReset(testSource, contact(i), nil); err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.applyReset(testSource, contact(20), nil), inport.ReasonRateLimited)
	if err := f.applyReset("192.0.2.2", contact(20), nil); err != nil {
		t.Errorf("ほかの送信元を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if err := f.applyReset(testSource, contact(20), nil); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// AUTH-28、CMN-07: 利用者が居る場合にだけ起きる失敗は、記録して、成功で戻る。利用者を引けない場合は、処理の失敗である。
func TestApplyResetFailures(t *testing.T) {
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		events []string
		failed bool
	}{
		"利用者を引けない": {func(f *fixture) { f.accounts.errs["FindByContact"] = errInjected }, []string{"FindByContact"}, true},
		"乱数を読めない":  {func(f *fixture) { f.random.err = errInjected }, []string{"FindByContact"}, false},
		"保管できない":   {func(f *fixture) { f.accounts.errs["SaveResetApplication"] = errInjected }, []string{"FindByContact", "SaveResetApplication"}, false},
		"案内を送れない":  {func(f *fixture) { f.notifier.err = errInjected }, []string{"FindByContact", "SaveResetApplication", "SendReset"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tt.inject(f)
			err := f.applyReset(testSource, ptr("alice@example.com"), nil)
			if tt.failed {
				wantFailure(t, err)
			} else if err != nil {
				t.Errorf("成功で戻らない: %v", err)
			}
			wantEvents(t, f.events, tt.events...)
			wantRecorded(t, f.log, f.applyResetEvent(outport.EventFailure))
		})
	}
}
