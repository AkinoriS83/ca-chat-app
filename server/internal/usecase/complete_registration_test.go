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

const validSecret = "正しい秘密 correct horse"

// addApplication は、有効な申し込みを加えて、その資格を返す。
func (f *fixture) addApplication(t *testing.T, contact string, seed byte) domain.Token {
	t.Helper()
	token := newToken(t, seed)
	f.accounts.applications[token.Hash()] = domain.Application{Contact: mustContact(t, contact), ExpiresAt: f.now.Add(24 * time.Hour)}
	return token
}

// completion は、正しい入力を作る。
func completion(confirmation string) inport.CompleteRegistrationInput {
	return inport.CompleteRegistrationInput{
		Caller: inport.Caller{Source: testSource}, Confirmation: ptr(confirmation),
		Handle: ptr("new_user"), DisplayName: ptr(" 新しい 利用者 "), Secret: ptr(validSecret),
	}
}

func (f *fixture) complete(in inport.CompleteRegistrationInput) error {
	return NewCompleteRegistration(f.accounts, f.hasher, f.limiter, f.log, f.clock).Execute(context.Background(), in)
}

// AUTH-11: 申し込みの連絡先の、利用者を作る。
func TestCompleteRegistration(t *testing.T) {
	f := newFixture(t)
	token := f.addApplication(t, "new@example.com", 1)
	if err := f.complete(completion(token.Reveal())); err != nil {
		t.Fatal(err)
	}
	wantEvents(t, f.events, "FindApplication", "FindByContact", "CompleteRegistration")
	got := f.accounts.users[len(f.accounts.users)-1]
	if got.contact != "new@example.com" || got.user.Handle.String() != "new_user" || got.user.DisplayName.String() != " 新しい 利用者 " || got.secret != fakeHash(validSecret) {
		t.Errorf("作った利用者が違う: %+v", got)
	}
	wantRecorded(t, f.log)
	// 使用済みの資格は、無効である。
	wantRejection(t, f.complete(completion(token.Reveal())), inport.ReasonConfirmationInvalid)
}

// AUTH-15: 資格が無効である、どの場合も、同じ値で拒否する(内容から区別できない)。AUTH-16、AUTH-17 より先に判定する。
func TestCompleteRegistrationInvalidConfirmation(t *testing.T) {
	taken, gone := outport.RegistrationContactTaken, outport.RegistrationApplicationGone
	tests := map[string]func(f *fixture, in *inport.CompleteRegistrationInput){
		"ない":         func(_ *fixture, in *inport.CompleteRegistrationInput) { in.Confirmation = nil },
		"形式が正しくない":   func(_ *fixture, in *inport.CompleteRegistrationInput) { in.Confirmation = ptr("x") },
		"当たる申し込みがない": func(_ *fixture, in *inport.CompleteRegistrationInput) { in.Confirmation = ptr(newToken(t, 9).Reveal()) },
		"期限ちょうど":     func(f *fixture, _ *inport.CompleteRegistrationInput) { f.now = f.now.Add(24 * time.Hour) },
		"連絡先が登録済み":   func(f *fixture, _ *inport.CompleteRegistrationInput) { f.addUser(t, "new@example.com", "id-new", "x") },
	}
	for name, change := range tests {
		for _, valid := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				f := newFixture(t)
				in := completion(f.addApplication(t, "new@example.com", 1).Reveal())
				if !valid {
					in.Handle, in.DisplayName, in.Secret = nil, nil, nil
				}
				change(f, &in)
				err := f.complete(in)
				if err != error(inport.Rejection{Reason: inport.ReasonConfirmationInvalid}) {
					t.Fatalf("拒否が違う: %#v", err)
				}
				if f.hasher.hashed != 0 {
					t.Errorf("拒否する要求で、秘密を計算した")
				}
				wantRecorded(t, f.log)
			})
		}
	}
	// 引いた後に、同時の要求が、先に完了した場合。
	for name, result := range map[string]outport.RegistrationResult{"申し込みが、なくなった": gone, "連絡先が、使われた": taken} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.accounts.result = &result
			err := f.complete(completion(f.addApplication(t, "new@example.com", 1).Reveal()))
			if err != error(inport.Rejection{Reason: inport.ReasonConfirmationInvalid}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
		})
	}
}

// AUTH-10: 期限の直前の資格は、使える。
func TestCompleteRegistrationJustBeforeExpiry(t *testing.T) {
	f := newFixture(t)
	token := f.addApplication(t, "new@example.com", 1)
	f.now = f.now.Add(24*time.Hour - time.Nanosecond)
	if err := f.complete(completion(token.Reveal())); err != nil {
		t.Fatal(err)
	}
}

// AUTH-16: 正しくない項目を、すべて、理由とともに示す。ない項目は、長さ 0 の値として扱う。
func TestCompleteRegistrationInvalidProfile(t *testing.T) {
	long := func(n int) *string { return ptr(strings.Repeat("a", n)) }
	for name, tt := range map[string]struct {
		handle, displayName, secret *string
		want                        inport.ProfileErrors
	}{
		"すべてない":     {nil, nil, nil, inport.ProfileErrors{Handle: inport.FieldTooShort, DisplayName: inport.FieldEmpty, Secret: inport.FieldTooShort}},
		"すべて長すぎる":   {long(21), long(51), long(129), inport.ProfileErrors{Handle: inport.FieldTooLong, DisplayName: inport.FieldTooLong, Secret: inport.FieldTooLong}},
		"使えない文字":    {ptr("Abc"), ptr("a\nb"), ptr(validSecret), inport.ProfileErrors{Handle: inport.FieldInvalidChar, DisplayName: inport.FieldInvalidChar}},
		"秘密だけが短すぎる": {ptr("abc"), ptr("a"), long(14), inport.ProfileErrors{Secret: inport.FieldTooShort}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token := f.addApplication(t, "new@example.com", 1)
			in := completion(token.Reveal())
			in.Handle, in.DisplayName, in.Secret = tt.handle, tt.displayName, tt.secret
			err := f.complete(in)
			if err != error(inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: tt.want}) {
				t.Fatalf("拒否が違う: %#v", err)
			}
			// 資格は、使えるままである。
			if err := f.complete(completion(token.Reveal())); err != nil {
				t.Errorf("入力し直せない: %v", err)
			}
		})
	}
}

// AUTH-17: 識別名が、使われている。
func TestCompleteRegistrationHandleTaken(t *testing.T) {
	f := newFixture(t)
	taken := outport.RegistrationHandleTaken
	f.accounts.result = &taken
	token := f.addApplication(t, "new@example.com", 1)
	wantRejection(t, f.complete(completion(token.Reveal())), inport.ReasonHandleTaken)
	if len(f.accounts.applications) != 1 {
		t.Errorf("申し込みが、残っていない")
	}
}

// AUTH-14: 送信元ごとに、1時間に20回まで。後の判定で拒否した要求も、数える。AUTH-15 より先に判定する。
func TestCompleteRegistrationLimit(t *testing.T) {
	f := newFixture(t)
	first := f.now
	for i := range 20 {
		if err := f.complete(completion("x")); err != error(inport.Rejection{Reason: inport.ReasonConfirmationInvalid}) {
			t.Fatalf("%d 回目: %v", i+1, err)
		}
	}
	f.now = first.Add(time.Hour - time.Nanosecond)
	wantRejection(t, f.complete(completion("x")), inport.ReasonRateLimited)
	wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventRateLimited, Operation: "complete_registration", Source: testSource})
	f.now = first.Add(time.Hour)
	wantRejection(t, f.complete(completion("x")), inport.ReasonConfirmationInvalid)
}

// CMN-07: 処理の失敗。記録して、返す。
func TestCompleteRegistrationFailures(t *testing.T) {
	for name, inject := range map[string]func(f *fixture){
		"申し込みを引けない": func(f *fixture) { f.accounts.errs["FindApplication"] = errInjected },
		"利用者を引けない":  func(f *fixture) { f.accounts.errs["FindByContact"] = errInjected },
		"計算できない":    func(f *fixture) { f.hasher.err = errInjected },
		"保管できない":    func(f *fixture) { f.accounts.errs["CompleteRegistration"] = errInjected },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			token := f.addApplication(t, "new@example.com", 1)
			inject(f)
			wantFailure(t, f.complete(completion(token.Reveal())))
			wantRecorded(t, f.log, outport.Event{At: f.now, Kind: outport.EventFailure, Operation: "complete_registration", Source: testSource})
		})
	}
	// 定めていない結果は、利用者を作ったことに、しない。
	f := newFixture(t)
	var unknown outport.RegistrationResult
	f.accounts.result = &unknown
	if err := f.complete(completion(f.addApplication(t, "new@example.com", 1).Reveal())); err == nil {
		t.Errorf("定めていない結果を、成功とした")
	}
}
