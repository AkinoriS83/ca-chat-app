package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) confirmContactChange(caller inport.Caller, change *string) error {
	return NewConfirmContactChange(f.accounts, f.sessions, f.limiter, f.log, f.clock).
		Execute(context.Background(), inport.ConfirmContactChangeInput{Caller: caller, Change: change})
}

func (f *fixture) confirmEvent(kind outport.EventKind) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "confirm_contact_change", Source: testSource, Actor: alice}
}

// AUTH-51: 連絡先を置き換える。以後、新しい連絡先で、ログインと、再設定の申し込みができ、以前の連絡先では、できない。
// 秘密と、ログイン状態は、変わらない。案内は、送らない。
func TestConfirmContactChange(t *testing.T) {
	f := newFixture(t)
	token := f.addChange(t, alice, newContact, 50)
	if err := f.confirmContactChange(as(alice), ptr(token.Reveal())); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "FindContactChange", "FindByContact", "ReplaceContact")
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log, f.confirmEvent(outport.EventContactReplaced))
	f.wantUnchanged(t)
	if len(f.notifier.sent) != 0 {
		t.Error("案内を、送った")
	}
	if _, err := f.login("", ptr("alice@example.com"), ptr(validSecret)); err != error(inport.Rejection{Reason: inport.ReasonLoginFailed}) {
		t.Errorf("以前の連絡先での、ログインの結果が違う: %v", err)
	}
	if out, err := f.login("", ptr(newContact), ptr(validSecret)); err != nil || out.User != aliceProfile {
		t.Errorf("新しい連絡先で、ログインできない: %v", err)
	}
	for _, contact := range []string{"alice@example.com", newContact} {
		if err := f.applyReset(testSource, ptr(contact), nil); err != nil {
			t.Fatal(err)
		}
	}
	if len(f.notifier.sent) != 1 || f.notifier.sent[0].to != newContact {
		t.Errorf("再設定の案内の宛先が違う: %+v", f.notifier.sent)
	}
}

// AUTH-57、AUTH-50: 資格が無効である、どの場合も、同じ値で拒否し、要求を行った利用者とともに、記録する。連絡先は、変わらない。
func TestConfirmContactChangeInvalid(t *testing.T) {
	result := func(r outport.ContactReplaceResult) func(f *fixture, t *testing.T) *string {
		return func(f *fixture, t *testing.T) *string {
			f.accounts.contactResult = &r
			return ptr(f.addChange(t, alice, newContact, 50).Reveal())
		}
	}
	for name, prepare := range map[string]func(f *fixture, t *testing.T) *string{
		"ない":       func(*fixture, *testing.T) *string { return nil },
		"空":        func(*fixture, *testing.T) *string { return ptr("") },
		"形式が正しくない": func(*fixture, *testing.T) *string { return ptr("x") },
		"当たらない":    func(_ *fixture, t *testing.T) *string { return ptr(newToken(t, 9).Reveal()) },
		"期限ちょうど": func(f *fixture, t *testing.T) *string {
			f.extendSession()
			token := f.addChange(t, alice, newContact, 50)
			f.now = f.now.Add(time.Hour)
			return ptr(token.Reveal())
		},
		"使用済み": func(f *fixture, t *testing.T) *string {
			token := f.addChange(t, alice, "alice@example.net", 50)
			if err := f.confirmContactChange(as(alice), ptr(token.Reveal())); err != nil {
				t.Fatal(err)
			}
			return ptr(token.Reveal())
		},
		"後の申し込みで使えなくなった": func(f *fixture, t *testing.T) *string {
			token := f.addChange(t, alice, newContact, 50)
			if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil); err != nil {
				t.Fatal(err)
			}
			return ptr(token.Reveal())
		},
		"ほかの利用者の申し込み": func(f *fixture, t *testing.T) *string { return ptr(f.addChange(t, bob, newContact, 50).Reveal()) },
		"利用者の連絡先である": func(f *fixture, t *testing.T) *string {
			return ptr(f.addChange(t, alice, "bob@example.com", 50).Reveal())
		},
		"自分の連絡先である": func(f *fixture, t *testing.T) *string {
			return ptr(f.addChange(t, alice, "alice@example.com", 50).Reveal())
		},
		"再設定のための資格":    func(f *fixture, t *testing.T) *string { return ptr(f.addReset(t, alice, 50).Reveal()) },
		"ログイン状態を示す資格":  func(*fixture, *testing.T) *string { return ptr(tokenOf(alice).Reveal()) },
		"引いた後に、除かれた":   result(outport.ContactChangeGone),
		"引いた後に、使われ始めた": result(outport.ContactTaken),
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			change := prepare(f, t)
			before := f.accounts.find(alice).contact
			f.log.recorded = nil
			if err := f.confirmContactChange(as(alice), change); err != error(inport.Rejection{Reason: inport.ReasonContactChangeInvalid}) {
				t.Errorf("拒否が違う: %#v", err)
			}
			wantRecorded(t, f.log, f.confirmEvent(outport.EventContactChangeInvalid))
			if f.accounts.find(alice).contact != before {
				t.Error("連絡先が、変わった")
			}
		})
	}
}

// AUTH-50: 期限の直前は、使える。
func TestConfirmContactChangeJustBeforeExpiry(t *testing.T) {
	f := newFixture(t)
	f.extendSession()
	token := f.addChange(t, alice, newContact, 50)
	f.now = f.now.Add(time.Hour - time.Nanosecond)
	if err := f.confirmContactChange(as(alice), ptr(token.Reveal())); err != nil {
		t.Error(err)
	}
}

// AUTH-56、CMN-11: 利用者ごとに、1時間に20回まで。AUTH-57 より先に判定する。上限による拒否では、資格を使えるままにする。
func TestConfirmContactChangeLimit(t *testing.T) {
	f := newFixture(t)
	f.extendSession()
	first := f.now
	for range 20 {
		wantRejection(t, f.confirmContactChange(as(alice), nil), inport.ReasonContactChangeInvalid)
	}
	f.now, f.log.recorded = first.Add(time.Hour-time.Nanosecond), nil
	token := f.addChange(t, alice, newContact, 50)
	wantRejection(t, f.confirmContactChange(as(alice), ptr(token.Reveal())), inport.ReasonRateLimited)
	wantRecorded(t, f.log, f.confirmEvent(outport.EventRateLimited))
	wantRejection(t, f.confirmContactChange(as(bob), nil), inport.ReasonContactChangeInvalid)
	f.now = first.Add(time.Hour)
	if err := f.confirmContactChange(as(alice), ptr(token.Reveal())); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-07、AUTH-51: 処理の失敗。記録して、返す。連絡先は、変わらず、資格は、使えるままである。
func TestConfirmContactChangeFailures(t *testing.T) {
	for _, operation := range []string{"FindContactChange", "FindByContact", "ReplaceContact"} {
		f := newFixture(t)
		token := f.addChange(t, alice, newContact, 50)
		f.accounts.errs[operation] = errInjected
		wantFailure(t, f.confirmContactChange(as(alice), ptr(token.Reveal())))
		wantRecorded(t, f.log, f.confirmEvent(outport.EventFailure))
		delete(f.accounts.errs, operation)
		if err := f.confirmContactChange(as(alice), ptr(token.Reveal())); err != nil {
			t.Errorf("%s の失敗の後に、資格を使えない: %v", operation, err)
		}
	}
	f := newFixture(t)
	f.accounts.contactResult = new(outport.ContactReplaceResult)
	if err := f.confirmContactChange(as(alice), ptr(f.addChange(t, alice, newContact, 50).Reveal())); !errors.Is(err, errUnknownResult) {
		t.Errorf("定めていない結果の扱いが違う: %v", err)
	}
}
