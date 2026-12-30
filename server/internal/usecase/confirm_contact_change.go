package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 連絡先の確認の完了の、頻度の上限(AUTH-56)。
const (
	confirmContactWindow    = time.Hour
	confirmContactMaxByUser = 20
)

// ConfirmContactChange は、連絡先の確認を完了する(AUTH-51)。inport.ConfirmContactChange を実装する。
type ConfirmContactChange struct {
	accounts outport.Accounts
	sessions outport.Sessions
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.ConfirmContactChange = (*ConfirmContactChange)(nil)

// NewConfirmContactChange は、ConfirmContactChange を作る。now は、現在の時刻を返す関数である。
func NewConfirmContactChange(accounts outport.Accounts, sessions outport.Sessions, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *ConfirmContactChange {
	return &ConfirmContactChange{accounts: accounts, sessions: sessions, limiter: limiter, log: log, now: now}
}

// Execute は、要求を行った利用者の連絡先を、その利用者の申し込みの、新しい連絡先に置き換える。ログイン状態は、変えない。
//
//   - 判定の順は、ログイン状態(AUTH-03)、頻度の上限(AUTH-56)、変更のための資格(AUTH-57)である。
//   - 資格が無効である、どの場合も、記録して、同じ理由で拒否する。ほかの利用者の申し込みの資格である場合と、新しい連絡先が、
//     利用者の連絡先である場合を含む。
//   - 新しい連絡先の重複は、先に引いて判定する。引いた後に、同時の要求が、使い始めた場合は、保管の操作の結果で、拒否する。
func (u *ConfirmContactChange) Execute(ctx context.Context, in inport.ConfirmContactChangeInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "confirm_contact_change", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return err
	}
	if !u.limiter.Allow(now, outport.Limit{Key: "contact_confirm:user:" + string(op.actor), Window: confirmContactWindow, Max: confirmContactMaxByUser}) {
		op.record(outport.EventRateLimited)
		return reject(inport.ReasonRateLimited)
	}

	token, err := domain.ParseToken(valueOrEmpty(in.Change))
	if err != nil {
		return rejectContactChange(op)
	}
	change, found, err := u.accounts.FindContactChange(ctx, op.actor, token.Hash())
	if err != nil {
		return op.fail("連絡先の変更の申し込みを引けなかった", err)
	}
	if !found || change.ExpiredAt(now) {
		return rejectContactChange(op)
	}
	_, _, taken, err := u.accounts.FindByContact(ctx, change.NewContact)
	if err != nil {
		return op.fail("連絡先の利用者を引けなかった", err)
	}
	if taken {
		return rejectContactChange(op)
	}

	result, err := u.accounts.ReplaceContact(ctx, op.actor, token.Hash())
	if err != nil {
		return op.fail("連絡先を置き換えられなかった", err)
	}
	switch result {
	case outport.ContactReplaced:
		op.record(outport.EventContactReplaced)
		return nil
	case outport.ContactChangeGone, outport.ContactTaken:
		// 引いた後に、同じ資格か、同じ連絡先の、別の要求が、先に完了したか、再び申し込まれた。
		return rejectContactChange(op)
	default:
		return op.fail("連絡先の置き換えの結果を、読めなかった", errUnknownResult)
	}
}

// rejectContactChange は、無効な資格による拒否を、記録して、返す(AUTH-57)。どの場合に当たったかを、分けない。
func rejectContactChange(op *operation) error {
	op.record(outport.EventContactChangeInvalid)
	return reject(inport.ReasonContactChangeInvalid)
}
