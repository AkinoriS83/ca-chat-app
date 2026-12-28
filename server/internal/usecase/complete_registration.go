package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 登録の完了の、頻度の上限(AUTH-14)。
const (
	completeWindow      = time.Hour
	completeMaxBySource = 20
)

// errUnknownResult は、出力ポートが、定めていない結果を返した。
var errUnknownResult = errors.New("定めていない結果である")

// CompleteRegistration は、登録を完了する(AUTH-11)。inport.CompleteRegistration を実装する。
type CompleteRegistration struct {
	accounts outport.Accounts
	hasher   outport.SecretHasher
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.CompleteRegistration = (*CompleteRegistration)(nil)

// NewCompleteRegistration は、CompleteRegistration を作る。now は、現在の時刻を返す関数である。
func NewCompleteRegistration(accounts outport.Accounts, hasher outport.SecretHasher, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *CompleteRegistration {
	return &CompleteRegistration{accounts: accounts, hasher: hasher, limiter: limiter, log: log, now: now}
}

// Execute は、申し込みの連絡先を、確認済みの連絡先とする利用者を作る。ログイン状態は、与えない。
//
//   - 判定の順は、頻度の上限(AUTH-14)、確認のための資格(AUTH-15)、3つの項目(AUTH-16)、識別名の重複(AUTH-17)である。
//   - 資格が無効である、どの場合も、同じ理由で拒否する。連絡先が、登録済みである場合を含む。
//   - 識別名が使われているかは、保管の操作の結果で決まる。先に引いても、書き込むまでの間に変わりうる。
func (u *CompleteRegistration) Execute(ctx context.Context, in inport.CompleteRegistrationInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "complete_registration", at: now, source: in.Source}

	if !u.limiter.Allow(now, outport.Limit{Key: "complete:source:" + in.Source, Window: completeWindow, Max: completeMaxBySource}) {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	// AUTH-15
	token, err := domain.ParseToken(valueOrEmpty(in.Confirmation))
	if err != nil {
		return reject(inport.ReasonConfirmationInvalid)
	}
	application, found, err := u.accounts.FindApplication(ctx, token.Hash())
	if err != nil {
		return op.fail("申し込みを引けなかった", err)
	}
	if !found || application.ExpiredAt(now) {
		return reject(inport.ReasonConfirmationInvalid)
	}
	_, _, registered, err := u.accounts.FindByContact(ctx, application.Contact)
	if err != nil {
		return op.fail("連絡先の利用者を引けなかった", err)
	}
	if registered {
		return reject(inport.ReasonConfirmationInvalid)
	}

	// AUTH-16: 3つの項目を、すべて検証してから、拒否する。ない項目は、長さ 0 の値として扱う。
	handle, handleErr := domain.NewHandle(valueOrEmpty(in.Handle))
	name, nameErr := domain.NewDisplayName(valueOrEmpty(in.DisplayName))
	secret, secretErr := domain.NewSecret(valueOrEmpty(in.Secret))
	invalid := inport.ProfileErrors{Handle: fieldReason(handleErr), DisplayName: fieldReason(nameErr), Secret: fieldReason(secretErr)}
	if invalid != (inport.ProfileErrors{}) {
		return inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: invalid}
	}

	stored, err := u.hasher.Hash(ctx, secret)
	if err != nil {
		return op.fail("認証に用いる秘密を計算できなかった", err)
	}
	result, err := u.accounts.CompleteRegistration(ctx, token.Hash(), handle, name, stored)
	if err != nil {
		return op.fail("利用者を保管できなかった", err)
	}
	switch result {
	case outport.RegistrationCompleted:
		return nil
	case outport.RegistrationApplicationGone, outport.RegistrationContactTaken:
		// 引いた後に、同じ資格か、同じ連絡先の、別の要求が、先に完了した。
		return reject(inport.ReasonConfirmationInvalid)
	case outport.RegistrationHandleTaken:
		return reject(inport.ReasonHandleTaken)
	default:
		return op.fail("利用者の保管の結果を、読めなかった", errUnknownResult)
	}
}

// valueOrEmpty は、ない項目を、長さ 0 の値にする。
func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// fieldReason は、項目の検証のエラーを、項目ごとの理由に直す(AUTH-16)。
func fieldReason(err error) inport.FieldReason {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, domain.ErrHandleTooShort), errors.Is(err, domain.ErrSecretTooShort):
		return inport.FieldTooShort
	case errors.Is(err, domain.ErrHandleTooLong), errors.Is(err, domain.ErrDisplayNameTooLong), errors.Is(err, domain.ErrSecretTooLong):
		return inport.FieldTooLong
	case errors.Is(err, domain.ErrDisplayNameEmpty):
		return inport.FieldEmpty
	default:
		return inport.FieldInvalidChar
	}
}
