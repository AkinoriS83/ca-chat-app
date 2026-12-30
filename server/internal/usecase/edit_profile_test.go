package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

func (f *fixture) editProfile(caller inport.Caller, handle, name *string) (inport.ProfileOutput, error) {
	return NewEditProfile(f.accounts, f.sessions, f.limiter, f.log, f.clock).
		Execute(context.Background(), inport.EditProfileInput{Caller: caller, Handle: handle, DisplayName: name})
}

func (f *fixture) editEvent(kind outport.EventKind) outport.Event {
	return outport.Event{At: f.now, Kind: kind, Operation: "edit_profile", Source: testSource, Actor: alice}
}

// wantProfile は、alice のプロフィールを確かめる。
func (f *fixture) wantProfile(t *testing.T, want inport.ProfileOutput) {
	t.Helper()
	if got := toProfile(f.accounts.find(alice).user); got != want {
		t.Errorf("プロフィールが違う: got %+v, want %+v", got, want)
	}
}

// AUTH-43: 伴う項目だけを置き換え、変更後のプロフィールを返す。現在の値と同じ値も、受け付けて、記録する。
func TestEditProfile(t *testing.T) {
	for name, tt := range map[string]struct {
		handle, displayName *string
		want                inport.ProfileOutput
		events              []string
	}{
		"識別名だけ":  {ptr("alice_2"), nil, inport.ProfileOutput{ID: string(alice), Handle: "alice_2", DisplayName: "表示名 alice"}, []string{"FindByHandle", "UpdateProfile"}},
		"表示名だけ":  {nil, ptr("新しい名前"), inport.ProfileOutput{ID: string(alice), Handle: "alice", DisplayName: "新しい名前"}, []string{"UpdateProfile"}},
		"両方":     {ptr("alice_2"), ptr("新しい名前"), inport.ProfileOutput{ID: string(alice), Handle: "alice_2", DisplayName: "新しい名前"}, []string{"FindByHandle", "UpdateProfile"}},
		"現在と同じ値": {ptr("alice"), ptr("表示名 alice"), aliceProfile, []string{"FindByHandle", "UpdateProfile"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			got, err := f.editProfile(as(alice), tt.handle, tt.displayName)
			if err != nil || got != tt.want {
				t.Fatalf("結果が違う: %+v %v", got, err)
			}
			f.wantProfile(t, tt.want)
			wantEvents(t, f.events, append([]string{"FindSession"}, tt.events...)...)
			if f.nowCalls != 1 {
				t.Errorf("時刻を取った回数: %d", f.nowCalls)
			}
			wantRecorded(t, f.log, f.editEvent(outport.EventProfileChanged))
		})
	}
}

// AUTH-46〜48: 拒否と、判定の順。拒否では、プロフィールは、変わらず、記録しない。伴わない項目は、検証しない。
func TestEditProfileRejections(t *testing.T) {
	long := ptr(strings.Repeat("あ", 200))
	profile := func(handle, name inport.FieldReason) inport.Rejection {
		return inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: inport.ProfileErrors{Handle: handle, DisplayName: name}}
	}
	for name, tt := range map[string]struct {
		handle, displayName *string
		want                inport.Rejection
	}{
		"AUTH-46 どちらもない":            {nil, nil, inport.Rejection{Reason: inport.ReasonInvalidInput}},
		"AUTH-47 識別名が短い":            {ptr("ab"), nil, profile(inport.FieldTooShort, 0)},
		"AUTH-47 識別名が空":             {ptr(""), nil, profile(inport.FieldTooShort, 0)},
		"AUTH-47 表示名が空":             {nil, ptr(""), profile(0, inport.FieldEmpty)},
		"AUTH-47 識別名は正しく、表示名が長い":    {ptr("alice_2"), long, profile(0, inport.FieldTooLong)},
		"AUTH-47 両方が正しくない":          {ptr("Alice"), long, profile(inport.FieldInvalidChar, inport.FieldTooLong)},
		"AUTH-47 は、AUTH-48 より先":     {ptr("bob"), long, profile(0, inport.FieldTooLong)},
		"AUTH-48 使われている識別名":         {ptr("bob"), nil, inport.Rejection{Reason: inport.ReasonHandleTaken}},
		"AUTH-48 使われている識別名と、正しい表示名": {ptr("bob"), ptr("新しい名前"), inport.Rejection{Reason: inport.ReasonHandleTaken}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			if _, err := f.editProfile(as(alice), tt.handle, tt.displayName); err != error(tt.want) {
				t.Errorf("拒否が違う: %#v", err)
			}
			f.wantProfile(t, aliceProfile)
			wantRecorded(t, f.log)
		})
	}
}

// AUTH-48: 引いた後に、同時の要求が、識別名を使い始めた場合も、同じ値で拒否する。
func TestEditProfileHandleTakenAfterLookup(t *testing.T) {
	f := newFixture(t)
	taken := outport.ProfileHandleTaken
	f.accounts.updateResult = &taken
	_, err := f.editProfile(as(alice), ptr("alice_2"), nil)
	wantRejection(t, err, inport.ReasonHandleTaken)
	wantRecorded(t, f.log)
}

// AUTH-45、CMN-11: 利用者ごとに、1時間に20回まで。拒否した要求も、数える。AUTH-46 より先に判定する。1回目から1時間ちょうどで、通る。
func TestEditProfileLimit(t *testing.T) {
	f := newFixture(t)
	first := f.now
	f.sessions.sessions[tokenOf(alice).Hash()] = domain.Session{ID: sessionOf(alice), User: alice, ExpiresAt: f.now.Add(24 * time.Hour)}
	for i := range 20 {
		var err error
		if i%2 == 0 {
			_, err = f.editProfile(as(alice), nil, ptr("名前"))
		} else if _, err = f.editProfile(as(alice), nil, nil); err == error(inport.Rejection{Reason: inport.ReasonInvalidInput}) {
			err = nil
		}
		if err != nil {
			t.Fatalf("%d 回目を、拒否した: %v", i+1, err)
		}
	}
	f.now, f.log.recorded = first.Add(time.Hour-time.Nanosecond), nil
	_, err := f.editProfile(as(alice), nil, nil)
	wantRejection(t, err, inport.ReasonRateLimited)
	wantRecorded(t, f.log, f.editEvent(outport.EventRateLimited))
	if _, err := f.editProfile(as(bob), nil, ptr("名前")); err != nil {
		t.Errorf("ほかの利用者を、拒否した: %v", err)
	}
	f.now = first.Add(time.Hour)
	if _, err := f.editProfile(as(alice), nil, ptr("名前")); err != nil {
		t.Errorf("1時間が過ぎた後も、拒否した: %v", err)
	}
}

// CMN-07: 処理の失敗。記録して、返す。
func TestEditProfileFailures(t *testing.T) {
	for _, operation := range []string{"FindByHandle", "UpdateProfile"} {
		f := newFixture(t)
		f.accounts.errs[operation] = errInjected
		_, err := f.editProfile(as(alice), ptr("alice_2"), nil)
		wantFailure(t, err)
		wantRecorded(t, f.log, f.editEvent(outport.EventFailure))
		f.wantProfile(t, aliceProfile)
	}
	f := newFixture(t)
	f.accounts.updateResult = new(outport.ProfileUpdateResult)
	if _, err := f.editProfile(as(alice), nil, ptr("名前")); !errors.Is(err, errUnknownResult) {
		t.Errorf("定めていない結果の扱いが違う: %v", err)
	}
}
