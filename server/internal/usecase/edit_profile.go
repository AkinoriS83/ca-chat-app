package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// プロフィールの編集の、頻度の上限(AUTH-45)。
const (
	editProfileWindow    = time.Hour
	editProfileMaxByUser = 20
)

// EditProfile は、プロフィールを編集する(AUTH-43)。inport.EditProfile を実装する。
type EditProfile struct {
	accounts outport.Accounts
	sessions outport.Sessions
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.EditProfile = (*EditProfile)(nil)

// NewEditProfile は、EditProfile を作る。now は、現在の時刻を返す関数である。
func NewEditProfile(accounts outport.Accounts, sessions outport.Sessions, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *EditProfile {
	return &EditProfile{accounts: accounts, sessions: sessions, limiter: limiter, log: log, now: now}
}

// Execute は、要求を行った利用者のプロフィールのうち、伴う項目を置き換え、変更後のプロフィールを返す。
//
//   - 判定の順は、ログイン状態(AUTH-03)、頻度の上限(AUTH-45)、項目の有無(AUTH-46)、伴う項目の検証(AUTH-47)、
//     識別名の重複(AUTH-48)である。
//   - 識別名の重複は、先に引いて判定する。引いた後に、同時の要求が、使い始めた場合は、保管の操作の結果で、同じ理由で拒否する。
//   - 現在の値と同じ値も、受け付け、記録する。
func (u *EditProfile) Execute(ctx context.Context, in inport.EditProfileInput) (inport.ProfileOutput, error) {
	now := u.now()
	op := &operation{log: u.log, name: "edit_profile", at: now, source: in.Source}

	if _, err := authenticate(ctx, u.sessions, op, in.Token); err != nil {
		return inport.ProfileOutput{}, err
	}
	if !u.limiter.Allow(now, outport.Limit{Key: "profile:user:" + string(op.actor), Window: editProfileWindow, Max: editProfileMaxByUser}) {
		op.record(outport.EventRateLimited)
		return inport.ProfileOutput{}, reject(inport.ReasonRateLimited)
	}
	if in.Handle == nil && in.DisplayName == nil {
		return inport.ProfileOutput{}, reject(inport.ReasonInvalidInput)
	}

	// AUTH-47: 伴う項目を、すべて検証してから、拒否する。
	var (
		handle  *domain.Handle
		name    *domain.DisplayName
		invalid inport.ProfileErrors
	)
	if in.Handle != nil {
		value, err := domain.NewHandle(*in.Handle)
		handle, invalid.Handle = &value, fieldReason(err)
	}
	if in.DisplayName != nil {
		value, err := domain.NewDisplayName(*in.DisplayName)
		name, invalid.DisplayName = &value, fieldReason(err)
	}
	if invalid != (inport.ProfileErrors{}) {
		return inport.ProfileOutput{}, inport.Rejection{Reason: inport.ReasonProfileInvalid, Profile: invalid}
	}

	if handle != nil {
		holder, found, err := u.accounts.FindByHandle(ctx, *handle)
		if err != nil {
			return inport.ProfileOutput{}, op.fail("識別名の利用者を引けなかった", err)
		}
		if found && holder.ID != op.actor {
			return inport.ProfileOutput{}, reject(inport.ReasonHandleTaken)
		}
	}
	updated, result, err := u.accounts.UpdateProfile(ctx, op.actor, handle, name)
	if err != nil {
		return inport.ProfileOutput{}, op.fail("プロフィールを置き換えられなかった", err)
	}
	switch result {
	case outport.ProfileUpdated:
		op.record(outport.EventProfileChanged)
		return toProfile(updated), nil
	case outport.ProfileHandleTaken:
		return inport.ProfileOutput{}, reject(inport.ReasonHandleTaken)
	default:
		return inport.ProfileOutput{}, op.fail("プロフィールの置き換えの結果を、読めなかった", errUnknownResult)
	}
}
