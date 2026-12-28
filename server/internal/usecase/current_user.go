package usecase

import (
	"context"
	"errors"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// errUserMissing は、ログイン状態の利用者が、居ない。利用者は、除かれないため、起きないはずである。
var errUserMissing = errors.New("ログイン状態の利用者が、居ない")

// CurrentUser は、ログイン状態を確かめ、ログインしている利用者を返す(AUTH-23)。inport.CurrentUser を実装する。
type CurrentUser struct {
	sessions outport.Sessions
	accounts outport.Accounts
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.CurrentUser = (*CurrentUser)(nil)

// NewCurrentUser は、CurrentUser を作る。now は、現在の時刻を返す関数である。
func NewCurrentUser(sessions outport.Sessions, accounts outport.Accounts, log outport.EventLog, now func() time.Time) *CurrentUser {
	return &CurrentUser{sessions: sessions, accounts: accounts, log: log, now: now}
}

// Execute は、要求を行った利用者のプロフィールを返す。
func (u *CurrentUser) Execute(ctx context.Context, in inport.CurrentUserInput) (inport.ProfileOutput, error) {
	op := &operation{log: u.log, name: "current_user", at: u.now(), source: in.Source}

	session, err := authenticate(ctx, u.sessions, op, in.Token)
	if err != nil {
		return inport.ProfileOutput{}, err
	}
	user, found, err := u.accounts.FindByID(ctx, session.User)
	if err != nil {
		return inport.ProfileOutput{}, op.fail("利用者を引けなかった", err)
	}
	if !found {
		return inport.ProfileOutput{}, op.fail("利用者を引けなかった", errUserMissing)
	}
	return toProfile(user), nil
}
