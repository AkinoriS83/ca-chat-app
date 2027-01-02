package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

const newSecret = "新しい秘密 battery staple"

// addReset は、有効な、再設定の申し込みを加えて、その資格を返す。
func (f *fixture) addReset(t *testing.T, user domain.UserID, seed byte) domain.Token {
	t.Helper()
	token := newToken(t, seed)
	f.accounts.resets[token.Hash()] = domain.ResetApplication{User: user, ExpiresAt: f.now.Add(time.Hour)}
	return token
}

func (f *fixture) newCompleteReset() *CompleteReset {
	return NewCompleteReset(f.accounts, f.store, f.blocks, f.hasher, f.limiter, f.delivery, f.notifier, f.log, f.detached, f.clock)
}

// completeReset は、再設定を完了し、切り離した処理の終わりを待つ。
func (f *fixture) completeReset(reset, secret *string) error {
	err := f.newCompleteReset().Execute(context.Background(), inport.CompleteResetInput{
		Caller: inport.Caller{Source: testSource}, Reset: reset, Secret: secret, Language: ptr("ja"),
	})
	f.detached.Wait()
	return err
}

func (f *fixture) completeResetEvent(kind outport.EventKind, subject domain.UserID) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "complete_reset", Source: testSource, Subject: subject}
}

// wantUnchanged は、秘密も、ログイン状態も、変わっていないことを確かめる。
func (f *fixture) wantUnchanged(t *testing.T) {
	t.Helper()
	if f.accounts.find(alice).secret != fakeHash(validSecret) || len(f.sessions.sessions) != 3 || len(f.delivery.terminated) != 0 {
		t.Errorf("秘密か、ログイン状態が、変わった")
	}
}

// AUTH-30、AUTH-21、AUTH-26、AUTH-09: 秘密を置き換え、すべてのログイン状態を無効にしてから、口を終わらせ、完了の案内を送る。
// ログインの制限は、その時点で終わる。ログイン状態は、与えない。
func TestCompleteReset(t *testing.T) {
	f := newFixture(t)
	if _, err := f.login("", ptr("alice@example.com"), ptr(validSecret)); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		_, _ = f.login("", ptr("alice@example.com"), ptr("x"))
	}
	token := f.addReset(t, alice, 1)
	f.events, f.log.recorded, f.nowCalls = nil, nil, 0
	if err := f.completeReset(ptr(token.Reveal()), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindResetApplication", "CompleteReset", "Terminate", "Terminate", "SendResetCompleted")
	if f.accounts.find(alice).secret != fakeHash(newSecret) || f.accounts.find(bob).secret != fakeHash(validSecret) {
		t.Errorf("置き換えた秘密が違う")
	}
	if len(f.sessions.sessions) != 2 || !slices.Contains(f.delivery.terminated, sessionOf(alice)) || slices.Contains(f.delivery.terminated, sessionOf(bob)) {
		t.Errorf("無効にしたログイン状態が違う: %v", f.delivery.terminated)
	}
	want := notice{kind: "再設定の完了", to: "alice@example.com", lang: domain.Japanese(), sentAt: f.now}
	if sent := f.notifier.sent[0]; sent != want {
		t.Errorf("案内が違う: %+v", sent)
	}
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log, f.completeResetEvent(outport.EventSecretReset, alice))

	// 新しい秘密で、すぐに、ログインできる。以前の秘密では、できない。
	if _, err := f.login("", ptr("alice@example.com"), ptr(newSecret)); err != nil {
		t.Errorf("新しい秘密で、ログインできない: %v", err)
	}
	_, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	wantRejection(t, err, inport.ReasonLoginFailed)
	// 使用済みの資格は、無効である。
	wantRejection(t, f.completeReset(ptr(token.Reveal()), ptr(validSecret)), inport.ReasonResetInvalid)
}

// AUTH-30: 案内を送り終えるのを、待たない。要求が中断された後も、送られる。送れなくても、成功であり、記録する。
func TestCompleteResetNotice(t *testing.T) {
	f := newFixture(t)
	f.notifier.hold = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	in := inport.CompleteResetInput{Reset: ptr(f.addReset(t, alice, 1).Reveal()), Secret: ptr(newSecret)}
	if err := f.newCompleteReset().Execute(ctx, in); err != nil {
		t.Fatal(err)
	}
	cancel()
	close(f.notifier.hold)
	f.detached.Wait()
	// 表示言語を伴わない要求では、英語である(LNG-07)。
	if len(f.notifier.sent) != 1 || f.notifier.sent[0].lang != domain.English() {
		t.Errorf("案内が違う: %+v", f.notifier.sent)
	}

	f = newFixture(t)
	f.notifier.err = errInjected
	if err := f.completeReset(ptr(f.addReset(t, alice, 1).Reveal()), ptr(newSecret)); err != nil {
		t.Errorf("成功で戻らない: %v", err)
	}
	if f.accounts.find(alice).secret != fakeHash(newSecret) {
		t.Errorf("秘密が、置き換わっていない")
	}
	wantRecorded(t, f.log, f.completeResetEvent(outport.EventSecretReset, alice), f.completeResetEvent(outport.EventFailure, alice))
}

// AUTH-34: 資格が無効である、どの場合も、同じ値で拒否する。AUTH-35、AUTH-41 より先に判定する。記録しない。
func TestCompleteResetInvalid(t *testing.T) {
	gone := outport.SecretReplacement{Result: outport.SecretTargetGone}
	for name, change := range map[string]func(f *fixture, reset **string){
		"ない":           func(_ *fixture, reset **string) { *reset = nil },
		"形式が正しくない":     func(_ *fixture, reset **string) { *reset = ptr("x") },
		"当たる申し込みがない":   func(_ *fixture, reset **string) { *reset = ptr(newToken(t, 9).Reveal()) },
		"期限ちょうど":       func(f *fixture, _ **string) { f.now = f.now.Add(time.Hour) },
		"確認のための資格である":  func(f *fixture, reset **string) { *reset = ptr(f.addApplication(t, "new@example.com", 9).Reveal()) },
		"ログイン状態の資格である": func(_ *fixture, reset **string) { *reset = ptr(tokenOf(alice).Reveal()) },
		"後の申し込みに替わった":  func(f *fixture, _ **string) { _ = f.applyReset(testSource, ptr("alice@example.com"), nil) },
		"引いた後に、なくなった":  func(f *fixture, _ **string) { f.accounts.replaceResult = &gone },
		"引いた後に、変わって消えた": func(f *fixture, _ **string) {
			f.accounts.stale, f.accounts.onStale = 1, func() { clear(f.accounts.resets) }
		},
	} {
		for secretName, secret := range map[string]*string{"正しい": ptr(newSecret), "短い": ptr("x"), "同じ": ptr(validSecret)} {
			// 引いた後の判定は、新しい秘密が正しい場合にだけ、行う。
			if strings.HasPrefix(name, "引いた後") && secretName != "正しい" {
				continue
			}
			t.Run(name+"、"+secretName, func(t *testing.T) {
				f := newFixture(t)
				// 申し込みの時の乱数(1 から)と、重ならない値にする。
				reset := ptr(f.addReset(t, alice, 50).Reveal())
				change(f, &reset)
				err := f.completeReset(reset, secret)
				if err != error(inport.Rejection{Reason: inport.ReasonResetInvalid}) {
					t.Fatalf("拒否が違う: %#v", err)
				}
				f.wantUnchanged(t)
				wantRecorded(t, f.log)
			})
		}
	}
}

// AUTH-29: 期限の直前の資格は、使える。
func TestCompleteResetJustBeforeExpiry(t *testing.T) {
	f := newFixture(t)
	token := f.addReset(t, alice, 1)
	f.now = f.now.Add(time.Hour - time.Nanosecond)
	if err := f.completeReset(ptr(token.Reveal()), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
}

// AUTH-35、AUTH-41: 新しい秘密の拒否。理由を示す。拒否の後も、同じ資格で、入力し直せる。記録しない。
func TestCompleteResetInvalidSecret(t *testing.T) {
	for name, tt := range map[string]struct {
		secret *string
		want   inport.Reason
	}{
		"ない":        {nil, inport.ReasonSecretTooShort},
		"14文字":      {ptr(strings.Repeat("あ", 14)), inport.ReasonSecretTooShort},
		"129文字":     {ptr(strings.Repeat("あ", 129)), inport.ReasonSecretTooLong},
		"現在の秘密と同じ値": {ptr(validSecret), inport.ReasonSecretUnchanged},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token := f.addReset(t, alice, 1)
			wantRejection(t, f.completeReset(ptr(token.Reveal()), tt.secret), tt.want)
			f.wantUnchanged(t)
			wantRecorded(t, f.log)
			if err := f.completeReset(ptr(token.Reveal()), ptr(strings.Repeat("あ", 15))); err != nil {
				t.Errorf("入力し直せない: %v", err)
			}
		})
	}
}

// AUTH-33、CMN-11: 送信元ごとに、1時間に20回まで。後の判定で拒否した要求も、数える。AUTH-34 より先に判定する。
// 登録の完了とは、別に数える。
func TestCompleteResetLimit(t *testing.T) {
	f := newFixture(t)
	first := f.now
	for i := range 20 {
		wantRejection(t, f.complete(completion("x")), inport.ReasonConfirmationInvalid)
		if err := f.completeReset(ptr("x"), nil); err != error(inport.Rejection{Reason: inport.ReasonResetInvalid}) {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.completeReset(ptr("x"), nil), inport.ReasonRateLimited)
	wantRecorded(t, f.log, f.completeResetEvent(outport.EventRateLimited, ""))
	f.now = first.Add(time.Hour)
	wantRejection(t, f.completeReset(ptr("x"), nil), inport.ReasonResetInvalid)
}

// AUTH-40: 判定に使った秘密が、変わっていた場合は、引くところから、やり直す。上限にも数えず、計算も、やり直さない。
func TestCompleteResetRetries(t *testing.T) {
	f := newFixture(t)
	f.accounts.stale = 2
	f.accounts.onStale = func() { f.accounts.find(alice).secret = fakeHash("別の置き換え") }
	if err := f.completeReset(ptr(f.addReset(t, alice, 1).Reveal()), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events,
		"FindResetApplication", "CompleteReset", "FindResetApplication", "CompleteReset", "FindResetApplication", "CompleteReset",
		"Terminate", "SendResetCompleted")
	if !slices.Equal(f.accounts.replacing, []domain.StoredSecret{fakeHash(validSecret), fakeHash("別の置き換え"), fakeHash("別の置き換え")}) {
		t.Errorf("判定に使った秘密を、読み直していない")
	}
	if len(f.limiter.limits) != 1 || f.hasher.hashed != 1 || len(f.hasher.verified) != 3 {
		t.Errorf("上限に %d回、計算 %d回、照合 %d回", len(f.limiter.limits), f.hasher.hashed, len(f.hasher.verified))
	}

	// 読み直した秘密と、同じ値になっていれば、AUTH-41 で拒否する。
	f = newFixture(t)
	f.accounts.stale = 1
	f.accounts.onStale = func() { f.accounts.find(alice).secret = fakeHash(newSecret) }
	wantRejection(t, f.completeReset(ptr(f.addReset(t, alice, 1).Reveal()), ptr(newSecret)), inport.ReasonSecretUnchanged)
}

// AUTH-40、CMN-07: 3回目も、変わっていた場合は、処理の失敗とする。何も変えず、資格は、使えるままである。
func TestCompleteResetGivesUp(t *testing.T) {
	f := newFixture(t)
	f.accounts.stale = 3
	token := f.addReset(t, alice, 1)
	err := f.completeReset(ptr(token.Reveal()), ptr(newSecret))
	if !errors.Is(err, errSecretKeepsChanging) || errors.As(err, new(inport.Rejection)) {
		t.Errorf("処理の失敗でない: %v", err)
	}
	if len(f.accounts.replacing) != 3 || len(f.log.recorded) != 1 || f.log.recorded[0].Kind != outport.EventFailure {
		t.Errorf("呼んだ回数か、記録が違う: %d %+v", len(f.accounts.replacing), f.log.recorded)
	}
	f.wantUnchanged(t)
	if err := f.completeReset(ptr(token.Reveal()), ptr(newSecret)); err != nil {
		t.Errorf("やり直せない: %v", err)
	}
}

// CMN-07: 処理の失敗。記録して、返す。秘密も、ログイン状態も、変えず、案内を送らない。
func TestCompleteResetFailures(t *testing.T) {
	for name, inject := range map[string]func(f *fixture){
		"申し込みを引けない": func(f *fixture) { f.accounts.errs["FindResetApplication"] = errInjected },
		"照合できない":    func(f *fixture) { f.hasher.err = errInjected },
		"計算できない":    func(f *fixture) { f.hasher.hashErr = errInjected },
		"置き換えられない":  func(f *fixture) { f.accounts.errs["CompleteReset"] = errInjected },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token := f.addReset(t, alice, 1)
			inject(f)
			wantFailure(t, f.completeReset(ptr(token.Reveal()), ptr(newSecret)))
			wantRecorded(t, f.log, f.completeResetEvent(outport.EventFailure, ""))
			f.wantUnchanged(t)
			if len(f.notifier.sent) != 0 {
				t.Errorf("案内を、送った")
			}
		})
	}
	// 定めていない結果は、置き換えたことに、しない。
	f := newFixture(t)
	f.accounts.replaceResult = &outport.SecretReplacement{}
	if err := f.completeReset(ptr(f.addReset(t, alice, 1).Reveal()), ptr(newSecret)); !errors.Is(err, errUnknownResult) {
		t.Errorf("定めていない結果の扱いが違う: %v", err)
	}
}
