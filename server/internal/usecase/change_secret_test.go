package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) changeSecret(caller inport.Caller, current, next *string) error {
	return NewChangeSecret(f.accounts, f.sessions, f.store, f.blocks, f.hasher, f.limiter, f.delivery, f.log, f.clock).
		Execute(context.Background(), inport.ChangeSecretInput{Caller: caller, Current: current, New: next})
}

func (f *fixture) changeEvent(kind outport.EventKind, actor domain.UserID) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "change_secret", Source: testSource, Actor: actor}
}

// AUTH-36、AUTH-26: 要求を行った利用者の秘密を置き換え、操作した端末を除く、すべてのログイン状態を無効にしてから、口を終わらせる。
func TestChangeSecret(t *testing.T) {
	f := newFixture(t)
	other, err := f.login("", ptr("alice@example.com"), ptr(validSecret))
	if err != nil {
		t.Fatal(err)
	}
	before := f.sessions.sessions[tokenOf(alice).Hash()]
	f.events, f.log.recorded, f.nowCalls = nil, nil, 0
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindSession", "FindSecretByID", "ChangeSecret", "Terminate")
	if f.nowCalls != 1 {
		t.Errorf("時刻を取った回数: %d", f.nowCalls)
	}
	wantRecorded(t, f.log, f.changeEvent(outport.EventSecretChanged, alice))
	if f.accounts.find(alice).secret != fakeHash(newSecret) || f.accounts.find(bob).secret != fakeHash(validSecret) {
		t.Errorf("置き換えた秘密が違う")
	}
	if f.sessions.sessions[tokenOf(alice).Hash()] != before || len(f.sessions.sessions) != 3 || slices.Contains(f.delivery.terminated, sessionOf(alice)) {
		t.Errorf("操作した端末か、ほかの利用者のログイン状態が、変わった")
	}
	_, err = f.currentUser(inport.Caller{Token: other.Token})
	wantRejection(t, err, inport.ReasonLoginRequired)
	// 案内は、送らない。
	if len(f.notifier.sent) != 0 {
		t.Errorf("案内を、送った")
	}
}

// AUTH-37、AUTH-42: 入力の拒否。照合せず、失敗に数えない。記録しない。新しい秘密の理由は、現在の秘密がない場合にも、示す。
func TestChangeSecretInvalidInput(t *testing.T) {
	short, long := ptr(strings.Repeat("あ", 14)), ptr(strings.Repeat("あ", 129))
	for name, tt := range map[string]struct {
		current, next *string
		want          inport.Reason
	}{
		"両方がない":         {nil, nil, inport.ReasonSecretTooShort},
		"新しい秘密がない":      {ptr(validSecret), nil, inport.ReasonSecretTooShort},
		"新しい秘密が短い":      {ptr(validSecret), short, inport.ReasonSecretTooShort},
		"新しい秘密が長い":      {ptr(validSecret), long, inport.ReasonSecretTooLong},
		"現在の秘密がなく、短い":   {nil, short, inport.ReasonSecretTooShort},
		"現在の秘密がなく、長い":   {nil, long, inport.ReasonSecretTooLong},
		"現在の秘密がない":      {nil, ptr(newSecret), inport.ReasonInvalidInput},
		"どちらも短く、同じ値":    {short, short, inport.ReasonSecretTooShort},
		"同じ値":           {ptr(validSecret), ptr(validSecret), inport.ReasonSecretUnchanged},
		"誤った現在の秘密と、同じ値": {ptr(newSecret), ptr(newSecret), inport.ReasonSecretUnchanged},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			wantRejection(t, f.changeSecret(as(alice), tt.current, tt.next), tt.want)
			if len(f.limiter.limits) != 0 || len(f.hasher.verified) != 0 {
				t.Errorf("数えたか、照合した")
			}
			f.wantUnchanged(t)
			wantRecorded(t, f.log)

			// ログイン状態の判定が、先である(AUTH-03)。
			err := f.changeSecret(inport.Caller{Source: testSource}, tt.current, tt.next)
			wantRejection(t, err, inport.ReasonLoginRequired)
			wantRecorded(t, f.log, f.changeEvent(outport.EventLoginRequired, ""))
		})
	}
}

// AUTH-39: 現在の秘密が、一致しない。長さ 0 の値も、照合する。
func TestChangeSecretWrongCurrent(t *testing.T) {
	for _, current := range []string{"", "違う", validSecret + " "} {
		f := newFixture(t)
		wantRejection(t, f.changeSecret(as(alice), ptr(current), ptr(newSecret)), inport.ReasonCurrentSecretWrong)
		if len(f.hasher.verified) != 1 || f.hasher.hashed != 0 {
			t.Errorf("照合 %d回、計算 %d回", len(f.hasher.verified), f.hasher.hashed)
		}
		f.wantUnchanged(t)
		wantRecorded(t, f.log, f.changeEvent(outport.EventSecretChangeFailed, alice))
	}
}

// AUTH-38: 4回の失敗に続く、正しい秘密は、通り、回数が、0 に戻る。
func TestChangeSecretSucceedsAfterFourFailures(t *testing.T) {
	f := newFixture(t)
	secrets := []string{validSecret, newSecret, validSecret}
	for i := range 2 {
		for range 4 {
			wantRejection(t, f.changeSecret(as(alice), ptr("x"), ptr(secrets[i+1])), inport.ReasonCurrentSecretWrong)
		}
		if err := f.changeSecret(as(alice), ptr(secrets[i]), ptr(secrets[i+1])); err != nil {
			t.Fatal(err)
		}
	}
}

// AUTH-38: 5回目の失敗から15分の間、正しい秘密も、照合せずに拒否する。この間の要求は、数えない。15分ちょうどで、0 に戻る。
// ログインの失敗とは、別に数える。再設定の完了では、0 に戻らない。
func TestChangeSecretBlocked(t *testing.T) {
	f := newFixture(t)
	f.sessions.sessions[tokenOf(alice).Hash()] = domain.Session{ID: sessionOf(alice), User: alice, ExpiresAt: f.now.Add(24 * time.Hour)}
	for range 5 {
		f.now = f.now.Add(time.Minute)
		wantRejection(t, f.changeSecret(as(alice), ptr("x"), ptr(newSecret)), inport.ReasonCurrentSecretWrong)
	}
	fifth := f.now
	f.log.recorded = nil
	for _, at := range []time.Duration{0, 10 * time.Minute, 15*time.Minute - time.Nanosecond} {
		f.now = fifth.Add(at)
		wantRejection(t, f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)), inport.ReasonChangeBlocked)
	}
	if len(f.hasher.verified) != 5 {
		t.Errorf("制限の間に、照合した: %d回", len(f.hasher.verified))
	}
	if got := f.log.recorded[2]; got != f.changeEvent(outport.EventSecretChangeBlocked, alice) {
		t.Errorf("記録が違う: %+v", got)
	}
	// 入力の拒否は、制限より先である(AUTH-42)。
	wantRejection(t, f.changeSecret(as(alice), ptr(newSecret), ptr(newSecret)), inport.ReasonSecretUnchanged)
	// ほかの利用者と、ログインは、制限されない。
	if err := f.changeSecret(as(bob), ptr(validSecret), ptr(newSecret)); err != nil {
		t.Errorf("ほかの利用者を、制限した: %v", err)
	}
	if err := f.completeReset(ptr(f.addReset(t, alice, 1).Reveal()), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	again, err := f.login("", ptr("alice@example.com"), ptr(newSecret))
	if err != nil {
		t.Fatalf("変更の制限が、ログインを妨げた: %v", err)
	}
	caller := inport.Caller{Token: again.Token, Source: testSource}
	wantRejection(t, f.changeSecret(caller, ptr(newSecret), ptr(validSecret)), inport.ReasonChangeBlocked)
	f.now = fifth.Add(15 * time.Minute)
	if err := f.changeSecret(caller, ptr(newSecret), ptr(validSecret)); err != nil {
		t.Errorf("15分の後も、拒否した: %v", err)
	}
}

// AUTH-38、AUTH-21: ログインが制限されていても、秘密を変更でき、変更によっては、ログインの制限は、終わらない。
func TestChangeSecretWhileLoginBlocked(t *testing.T) {
	f := newFixture(t)
	for range 5 {
		_, _ = f.login("", ptr("alice@example.com"), ptr("x"))
	}
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	_, err := f.login("", ptr("alice@example.com"), ptr(newSecret))
	wantRejection(t, err, inport.ReasonLoginBlocked)
}

// AUTH-38: 同時の要求でも、照合は、5回を超えない。
func TestConcurrentChangeAttempts(t *testing.T) {
	f := newFixture(t)
	const n = 12
	errs := make([]error, n)
	change := NewChangeSecret(f.accounts, f.sessions, f.store, f.blocks, f.hasher, f.limiter, f.delivery, f.log, func() time.Time { return f.now })
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			errs[i] = change.Execute(context.Background(), inport.ChangeSecretInput{Caller: as(alice), Current: ptr("x"), New: ptr(newSecret)})
		})
	}
	wg.Wait()
	counts := map[error]int{}
	for _, err := range errs {
		counts[err]++
	}
	wrong, blocked := counts[inport.Rejection{Reason: inport.ReasonCurrentSecretWrong}], counts[inport.Rejection{Reason: inport.ReasonChangeBlocked}]
	if len(f.hasher.verified) != 5 || wrong != 5 || blocked != n-5 {
		t.Errorf("照合 %d回、失敗 %d、制限 %d", len(f.hasher.verified), wrong, blocked)
	}
}

// AUTH-40: 判定に使った秘密が、変わっていた場合は、ログイン状態の判定から、やり直す。試行を数え直さず、計算も、やり直さない。
func TestChangeSecretRetries(t *testing.T) {
	f := newFixture(t)
	f.accounts.stale = 2
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events,
		"FindSession", "FindSecretByID", "ChangeSecret", "FindSession", "FindSecretByID", "ChangeSecret", "FindSession", "FindSecretByID", "ChangeSecret")
	if len(f.limiter.limits) != 1 || f.hasher.hashed != 1 || len(f.hasher.verified) != 3 {
		t.Errorf("試行 %d回、計算 %d回、照合 %d回", len(f.limiter.limits), f.hasher.hashed, len(f.hasher.verified))
	}

	for name, tt := range map[string]struct {
		onStale func(f *fixture)
		want    inport.Reason
		event   outport.EventKind
		actor   domain.UserID
	}{
		"秘密が置き換えられた": {
			func(f *fixture) { f.accounts.find(alice).secret = fakeHash("別の置き換え") },
			inport.ReasonCurrentSecretWrong, outport.EventSecretChangeFailed, alice,
		},
		"ログイン状態も無効になった": {
			func(f *fixture) {
				f.accounts.find(alice).secret = fakeHash("別の置き換え")
				f.sessions.removeOf(alice, nil)
			},
			inport.ReasonLoginRequired, outport.EventLoginRequired, alice,
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.accounts.stale, f.accounts.onStale = 1, func() { tt.onStale(f) }
			wantRejection(t, f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)), tt.want)
			wantRecorded(t, f.log, f.changeEvent(tt.event, tt.actor))
			if len(f.accounts.replacing) != 1 {
				t.Errorf("以前の秘密との照合で、置き換えようとした")
			}
		})
	}
}

// AUTH-40、CMN-07: 3回目も、変わっていた場合は、処理の失敗とする。
func TestChangeSecretGivesUp(t *testing.T) {
	f := newFixture(t)
	f.accounts.stale = 3
	err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret))
	if !errors.Is(err, errSecretKeepsChanging) || errors.As(err, new(inport.Rejection)) {
		t.Errorf("処理の失敗でない: %v", err)
	}
	if len(f.accounts.replacing) != 3 || len(f.log.recorded) != 1 || f.log.recorded[0].Kind != outport.EventFailure {
		t.Errorf("呼んだ回数か、記録が違う: %d %+v", len(f.accounts.replacing), f.log.recorded)
	}
	f.wantUnchanged(t)
}

// AUTH-03、AUTH-40: ログイン状態を確かめた後に、なくなっていた場合。
func TestChangeSecretSessionGone(t *testing.T) {
	f := newFixture(t)
	f.accounts.replaceResult = &outport.SecretReplacement{Result: outport.SecretTargetGone}
	wantRejection(t, f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)), inport.ReasonLoginRequired)
	wantRecorded(t, f.log, f.changeEvent(outport.EventLoginRequired, alice))
	f.wantUnchanged(t)
}

// CMN-07: 処理の失敗。記録して、返す。秘密も、ログイン状態も、変えない。
func TestChangeSecretFailures(t *testing.T) {
	for name, tt := range map[string]struct {
		inject func(f *fixture)
		actor  domain.UserID
	}{
		"ログイン状態を引けない": {func(f *fixture) { f.sessions.errs["FindSession"] = errInjected }, ""},
		"秘密を引けない":     {func(f *fixture) { f.accounts.errs["FindSecretByID"] = errInjected }, alice},
		"照合できない":      {func(f *fixture) { f.hasher.err = errInjected }, alice},
		"計算できない":      {func(f *fixture) { f.hasher.hashErr = errInjected }, alice},
		"置き換えられない":    {func(f *fixture) { f.accounts.errs["ChangeSecret"] = errInjected }, alice},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			tt.inject(f)
			wantFailure(t, f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)))
			wantRecorded(t, f.log, f.changeEvent(outport.EventFailure, tt.actor))
			f.wantUnchanged(t)
		})
	}
	f := newFixture(t)
	f.accounts.replaceResult = &outport.SecretReplacement{}
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); !errors.Is(err, errUnknownResult) {
		t.Errorf("定めていない結果の扱いが違う: %v", err)
	}
	f = newFixture(t)
	f.accounts.users = nil
	if err := f.changeSecret(as(alice), ptr(validSecret), ptr(newSecret)); !errors.Is(err, errUserMissing) {
		t.Errorf("利用者が居ない場合の扱いが違う: %v", err)
	}
}
