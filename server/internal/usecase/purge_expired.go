package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// PurgeExpired は、期限を過ぎたものを消す(AUTH-10、AUTH-29、AUTH-50)。inport.PurgeExpired を実装する。
//
// 消すことは、整理である。期限による拒否は、消したかどうかに依らず、使う時点で判定する。
type PurgeExpired struct {
	accounts outport.Accounts
	sessions outport.Sessions
	limiter  outport.Limiter
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.PurgeExpired = (*PurgeExpired)(nil)

// NewPurgeExpired は、PurgeExpired を作る。now は、現在の時刻を返す関数である。
func NewPurgeExpired(accounts outport.Accounts, sessions outport.Sessions, limiter outport.Limiter, log outport.EventLog, now func() time.Time) *PurgeExpired {
	return &PurgeExpired{accounts: accounts, sessions: sessions, limiter: limiter, log: log, now: now}
}

// Execute は、登録の申し込み、再設定の申し込み、連絡先の変更の申し込み、ログイン状態、計数の記録の順に消す。1つが失敗しても、残りを行い、最初の失敗を返す。
func (u *PurgeExpired) Execute(ctx context.Context, _ inport.PurgeExpiredInput) error {
	now := u.now()
	op := &operation{log: u.log, name: "purge_expired", at: now}

	var first error
	failed := func(what string, err error) {
		if err = op.fail(what, err); first == nil {
			first = err
		}
	}
	if err := u.accounts.DeleteExpiredApplications(ctx, now); err != nil {
		failed("期限を過ぎた申し込みを消せなかった", err)
	}
	if err := u.accounts.DeleteExpiredResetApplications(ctx, now); err != nil {
		failed("期限を過ぎた、再設定の申し込みを消せなかった", err)
	}
	if err := u.accounts.DeleteExpiredContactChanges(ctx, now); err != nil {
		failed("期限を過ぎた、連絡先の変更の申し込みを消せなかった", err)
	}
	if err := u.sessions.DeleteExpiredSessions(ctx, now); err != nil {
		failed("期限を過ぎたログイン状態を消せなかった", err)
	}
	u.limiter.Purge(now)
	return first
}
