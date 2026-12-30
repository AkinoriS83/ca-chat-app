package usecase

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

const newContact = "new@example.com"

func (f *fixture) newApplyContactChange() *ApplyContactChange {
	return NewApplyContactChange(f.accounts, f.sessions, f.hasher, f.notifier, f.limiter, f.log, f.detached, f.clock, f.random, testAppURL)
}

// applyContactChange は、申し込み、切り離した処理の終わりを待つ。
func (f *fixture) applyContactChange(caller inport.Caller, current, contact, language *string) error {
	err := f.newApplyContactChange().Execute(context.Background(), inport.ApplyContactChangeInput{
		Caller: caller, Current: current, Contact: contact, Language: language,
	})
	f.detached.Wait()
	return err
}

func (f *fixture) applyChangeEvent(kind outport.EventKind) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "apply_contact_change", Source: testSource, Actor: alice}
}

// addChange は、有効な、連絡先の変更の申し込みを加えて、その資格を返す。
func (f *fixture) addChange(t *testing.T, user domain.UserID, contact string, seed byte) domain.Token {
	t.Helper()
	token := newToken(t, seed)
	f.accounts.changes[token.Hash()] = domain.ContactChange{User: user, NewContact: mustContact(t, contact), ExpiresAt: f.now.Add(time.Hour)}
	return token
}

// extendSession は、alice のログイン状態を、1日の間、有効にする。
func (f *fixture) extendSession() {
	f.sessions.sessions[tokenOf(alice).Hash()] = domain.Session{ID: sessionOf(alice), User: alice, ExpiresAt: f.now.Add(24 * time.Hour)}
}

// AUTH-49、AUTH-50、AUTH-09: 照合してから、申し込みを保管し、新しい連絡先へ、案内を送る。案内には、保管した期限と、資格を含む行き先を渡す。
// 連絡先、秘密、ログイン状態は、変わらない。
func TestApplyContactChange(t *testing.T) {
	f := newFixture(t)
	old := f.addChange(t, alice, "older@example.com", 50)
	if err := f.applyContactChange(as(alice), ptr(validSecret), ptr("New@Example.com"), ptr("ja")); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "FindSecretByID", "FindByContact", "SaveContactChange", "SendContactChange")
	token := newToken(t, 1)
	change, found := f.accounts.changes[token.Hash()]
	if !found || change.User != alice || change.NewContact.String() != newContact || !change.ExpiresAt.Equal(f.now.Add(time.Hour)) {
		t.Errorf("保管した申し込みが違う: %+v %v", change, found)
	}
	want := notice{
		kind: "連絡先の変更", to: newContact, link: "http://localhost:8080/#contact=" + token.Reveal(),
		lang: domain.Japanese(), sentAt: f.now, expiresAt: f.now.Add(time.Hour),
	}
	if len(f.notifier.sent) != 1 || f.notifier.sent[0] != want {
		t.Errorf("案内が違う: %+v", f.notifier.sent)
	}
	if _, found := f.accounts.changes[old.Hash()]; found {
		t.Error("以前の資格が、使えるままである")
	}
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log, f.applyChangeEvent(outport.EventContactChangeApplied))
	f.wantUnchanged(t)
	if f.accounts.find(alice).contact != "alice@example.com" {
		t.Error("申し込みだけで、連絡先が変わった")
	}
}

// AUTH-49: 新しい連絡先が、利用者の連絡先である場合(ほかの利用者、要求を行った利用者)も、同じ結果を返し、同じ記録を残す。
// 案内を送らず、以前の資格を、使えなくする。登録を完了していない申し込みの連絡先は、利用者の連絡先でない。
func TestApplyContactChangeToTakenContact(t *testing.T) {
	for _, contact := range []string{"bob@example.com", "ALICE@example.com"} {
		f := newFixture(t)
		old := f.addChange(t, alice, newContact, 50)
		if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(contact), nil); err != nil {
			t.Fatal(err)
		}
		wantEvents(t, f.events, "FindSession", "FindSecretByID", "FindByContact", "DeleteContactChange")
		if _, found := f.accounts.changes[old.Hash()]; found || len(f.accounts.changes) != 0 {
			t.Error("以前の資格が、使えるままである")
		}
		wantRecorded(t, f.log, f.applyChangeEvent(outport.EventContactChangeApplied))
	}

	f := newFixture(t)
	f.addApplication(t, "applied@example.com", 9)
	if err := f.applyContactChange(as(alice), ptr(validSecret), ptr("applied@example.com"), nil); err != nil || len(f.notifier.sent) != 1 {
		t.Errorf("申し込みだけの連絡先へ、案内を送らない: %v", err)
	}
}

// AUTH-49、AC-9: 案内を送り終えるのを、待たない。要求が中断された後も、案内は送られる。
func TestApplyContactChangeDoesNotWait(t *testing.T) {
	f := newFixture(t)
	f.notifier.hold = make(chan struct{})
	ctx, cancel := context.WithCancel(context.Background())
	if err := f.newApplyContactChange().Execute(ctx, inport.ApplyContactChangeInput{Caller: as(alice), Current: ptr(validSecret), Contact: ptr(newContact)}); err != nil {
		t.Fatal(err)
	}
	cancel()
	close(f.notifier.hold)
	f.detached.Wait()
	if len(f.notifier.sent) != 1 {
		t.Error("中断された後に、案内が送られない")
	}
}

// LNG-07: 添えられた表示言語から決めた言語で送る。ない場合と、対応しない値の場合は、英語である。
func TestApplyContactChangeLanguage(t *testing.T) {
	for language, want := range map[*string]domain.Language{ptr("ja"): domain.Japanese(), ptr("en"): domain.English(), ptr("fr"): domain.English(), nil: domain.English()} {
		f := newFixture(t)
		if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), language); err != nil {
			t.Fatal(err)
		}
		if got := f.notifier.sent[0].lang; got != want {
			t.Errorf("案内の言語が違う: %+v", got)
		}
	}
}

// AUTH-52: 入力の拒否。照合せず、失敗にも、頻度の上限にも数えない。連絡先が正しくないことは、現在の秘密がない場合にも、示す。
func TestApplyContactChangeInvalidInput(t *testing.T) {
	for name, tt := range map[string]struct {
		current, contact *string
		want             inport.Reason
	}{
		"両方がない":             {nil, nil, inport.ReasonContactInvalid},
		"連絡先がない":            {ptr(validSecret), nil, inport.ReasonContactInvalid},
		"連絡先が空":             {ptr(validSecret), ptr(""), inport.ReasonContactInvalid},
		"連絡先の形式が正しくない":      {ptr(validSecret), ptr("a@b"), inport.ReasonContactInvalid},
		"現在の秘密がなく、形式が正しくない": {nil, ptr("a@b"), inport.ReasonContactInvalid},
		"誤った現在の秘密と、正しくない形式": {ptr("x"), ptr("a@b"), inport.ReasonContactInvalid},
		"現在の秘密がない":          {nil, ptr(newContact), inport.ReasonInvalidInput},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantRejection(t, f.applyContactChange(as(alice), tt.current, tt.contact, nil), tt.want)
			wantEvents(t, f.events, "FindSession")
			if len(f.limiter.limits) != 0 || len(f.hasher.verified) != 0 {
				t.Error("数えたか、照合した")
			}
			wantRecorded(t, f.log)
		})
	}
}

// AUTH-54: 現在の秘密が、一致しない。長さ 0 の値も、照合する。以前の申し込みは、変わらず、頻度の上限には、数えない。
func TestApplyContactChangeWrongCurrent(t *testing.T) {
	for _, current := range []string{"", "違う", validSecret + " "} {
		f := newFixture(t)
		old := f.addChange(t, alice, newContact, 50)
		wantRejection(t, f.applyContactChange(as(alice), ptr(current), ptr(newContact), nil), inport.ReasonCurrentSecretWrong)
		if _, found := f.accounts.changes[old.Hash()]; !found || len(f.hasher.verified) != 1 || len(f.limiter.requests) != 0 {
			t.Errorf("申し込み %v、照合 %d回、頻度の上限 %v", found, len(f.hasher.verified), f.limiter.requests)
		}
		wantRecorded(t, f.log, f.applyChangeEvent(outport.EventContactChangeFailed))
	}
}

// AUTH-38、AUTH-53: 秘密の変更での失敗と、合わせて数え、5回で、どちらも制限する。最後の失敗から15分ちょうどで、0 に戻る。
// ログインの失敗とは、別に数える。
func TestCurrentSecretAttemptsAreShared(t *testing.T) {
	f := newFixture(t)
	f.extendSession()
	for range 4 {
		_, _ = f.login("", ptr("alice@example.com"), ptr("x"))
	}
	for i := range 5 {
		var err error
		if i%2 == 0 {
			err = f.applyContactChange(as(alice), ptr("x"), ptr(newContact), nil)
		} else {
			err = f.changeSecret(as(alice), ptr("x"), ptr(newSecret))
		}
		wantRejection(t, err, inport.ReasonCurrentSecretWrong)
	}
	fifth, verified := f.now, len(f.hasher.verified)
	f.now, f.log.recorded = fifth.Add(15*time.Minute-time.Nanosecond), nil
	wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil), inport.ReasonChangeBlocked)
	wantRejection(t, f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)), inport.ReasonChangeBlocked)
	wantRecorded(t, f.log, f.applyChangeEvent(outport.EventContactChangeBlocked), f.changeEvent(outport.EventSecretChangeBlocked, alice))
	if len(f.hasher.verified) != verified {
		t.Error("制限の間に、照合した")
	}
	// 入力の拒否は、制限より先である。ほかの利用者と、ログインは、制限されない。
	wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), nil, nil), inport.ReasonContactInvalid)
	if err := f.applyContactChange(as(bob), ptr(validSecret), ptr(newContact), nil); err != nil {
		t.Errorf("ほかの利用者を、制限した: %v", err)
	}
	if _, err := f.login("", ptr("alice@example.com"), ptr(validSecret)); err != nil {
		t.Errorf("ログインを、妨げた: %v", err)
	}
	f.now = fifth.Add(15 * time.Minute)
	if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil); err != nil {
		t.Errorf("15分の後も、拒否した: %v", err)
	}
}

// AUTH-38: 照合の成功で、0 に戻る。頻度の上限で拒否された要求(AUTH-55)の、照合の成功を含む。
func TestApplyContactChangeClearsAttempts(t *testing.T) {
	f := newFixture(t)
	for range 3 {
		if err := f.applyContactChange(as(bob), ptr(validSecret), ptr(newContact), nil); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		for range 4 {
			wantRejection(t, f.changeSecret(as(alice), ptr("x"), ptr(newSecret)), inport.ReasonCurrentSecretWrong)
		}
		wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil), inport.ReasonRateLimited)
	}
	for range 6 {
		wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil), inport.ReasonRateLimited)
	}
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); err != nil {
		t.Errorf("正しい秘密での申し込みが、秘密の変更を、妨げた: %v", err)
	}
}

// AUTH-55、CMN-11: 宛先の連絡先ごとに、1時間に3回まで。別の利用者の申し込みにも、及ぶ。登録と、再設定の申し込みとは、別に数える。
func TestApplyContactChangeLimitByContact(t *testing.T) {
	for _, contact := range []string{newContact, "carol@example.com"} {
		f := newFixture(t)
		f.extendSession()
		first := f.now
		for range 3 {
			if err := f.apply(testSource, ptr(contact)); err != nil {
				t.Fatal(err)
			}
			if err := f.applyReset(testSource, ptr(contact), nil); err != nil {
				t.Fatal(err)
			}
		}
		for i, given := range []string{contact, strings.ToUpper(contact), contact} {
			if err := f.applyContactChange(as([]domain.UserID{alice, bob, bob}[i]), ptr(validSecret), ptr(given), nil); err != nil {
				t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
			}
		}
		f.now, f.log.recorded = first.Add(time.Hour-time.Nanosecond), nil
		old := f.addChange(t, alice, newContact, 50)
		wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), ptr(contact), nil), inport.ReasonRateLimited)
		wantRecorded(t, f.log, f.applyChangeEvent(outport.EventRateLimited))
		if _, found := f.accounts.changes[old.Hash()]; !found {
			t.Error("拒否した申し込みで、以前の資格が、使えなくなった")
		}
		if err := f.applyContactChange(as(alice), ptr(validSecret), ptr("another@example.com"), nil); err != nil {
			t.Errorf("ほかの連絡先を、拒否した: %v", err)
		}
		f.now = first.Add(time.Hour)
		if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(contact), nil); err != nil {
			t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
		}
		for _, limit := range f.limiter.limits {
			if strings.Contains(limit.Key, "@") {
				t.Errorf("単位に、連絡先が含まれている: %q", limit.Key)
			}
		}
	}
}

// AUTH-55、CMN-11: 利用者ごとに、1時間に20回まで。照合に失敗した申し込みは、数えない。
func TestApplyContactChangeLimitByUser(t *testing.T) {
	f := newFixture(t)
	f.extendSession()
	first := f.now
	contact := func(i int) *string { return ptr(fmt.Sprintf("new%d@example.com", i)) }
	for i := range 20 {
		wantRejection(t, f.applyContactChange(as(alice), ptr("x"), contact(i), nil), inport.ReasonCurrentSecretWrong)
		if err := f.applyContactChange(as(alice), ptr(validSecret), contact(i), nil); err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.applyContactChange(as(alice), ptr(validSecret), contact(20), nil), inport.ReasonRateLimited)
	if err := f.applyContactChange(as(bob), ptr(validSecret), contact(20), nil); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if err := f.applyContactChange(as(alice), ptr(validSecret), contact(20), nil); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// AUTH-49、CMN-07: 案内を送る場合にだけ起きる失敗は、記録して、成功で戻る。資格を作れない場合も、以前の資格は、使えなくなる。
// 案内を送るかどうかに依らずに起きる失敗は、処理の失敗である。
func TestApplyContactChangeFailures(t *testing.T) {
	failure, applied := outport.EventFailure, outport.EventContactChangeApplied
	for name, tt := range map[string]struct {
		inject   func(f *fixture)
		contact  string
		failed   bool
		remains  bool // 以前の申し込みが、残る
		recorded []outport.EventKind
	}{
		"秘密を引けない":     {func(f *fixture) { f.accounts.errs["FindSecretByID"] = errInjected }, newContact, true, true, []outport.EventKind{failure}},
		"照合できない":      {func(f *fixture) { f.hasher.err = errInjected }, newContact, true, true, []outport.EventKind{failure}},
		"利用者を引けない":    {func(f *fixture) { f.accounts.errs["FindByContact"] = errInjected }, newContact, true, true, []outport.EventKind{failure}},
		"保管できない":      {func(f *fixture) { f.accounts.errs["SaveContactChange"] = errInjected }, newContact, true, true, []outport.EventKind{failure}},
		"除けない":        {func(f *fixture) { f.accounts.errs["DeleteContactChange"] = errInjected }, "bob@example.com", true, true, []outport.EventKind{failure}},
		"乱数を読めない":     {func(f *fixture) { f.random.err = errInjected }, newContact, false, false, []outport.EventKind{failure, applied}},
		"乱数を読めず、除けない": {func(f *fixture) { f.random.err, f.accounts.errs["DeleteContactChange"] = errInjected, errInjected }, newContact, true, true, []outport.EventKind{failure, failure}},
		"案内を送れない":     {func(f *fixture) { f.notifier.err = errInjected }, newContact, false, false, []outport.EventKind{applied, failure}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			old := f.addChange(t, alice, "older@example.com", 50)
			tt.inject(f)
			err := f.applyContactChange(as(alice), ptr(validSecret), ptr(tt.contact), nil)
			if tt.failed {
				wantFailure(t, err)
			} else if err != nil {
				t.Errorf("成功で戻らない: %v", err)
			}
			if _, found := f.accounts.changes[old.Hash()]; found != tt.remains {
				t.Errorf("以前の申し込みの有無が違う: %v", found)
			}
			var want []outport.Event
			for _, kind := range tt.recorded {
				want = append(want, f.applyChangeEvent(kind))
			}
			wantRecorded(t, f.log, want...)
		})
	}
	f := newFixture(t)
	f.accounts.users = nil
	if err := f.applyContactChange(as(alice), ptr(validSecret), ptr(newContact), nil); !errors.Is(err, errUserMissing) {
		t.Errorf("利用者が居ない場合の扱いが違う: %v", err)
	}
}
