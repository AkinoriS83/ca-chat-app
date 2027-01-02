package usecase

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Logout は、ログアウトし、プレゼンスの変化を届ける(AUTH-25、PRES-04)。inport.Logout を実装する。
type Logout struct {
	sessions outport.Sessions
	store    outport.MessageStore
	blocks   outport.Blocks
	delivery outport.Delivery
	log      outport.EventLog
	now      func() time.Time
}

var _ inport.Logout = (*Logout)(nil)

// NewLogout は、Logout を作る。now は、現在の時刻を返す関数である。
func NewLogout(sessions outport.Sessions, store outport.MessageStore, blocks outport.Blocks, delivery outport.Delivery, log outport.EventLog, now func() time.Time) *Logout {
	return &Logout{sessions: sessions, store: store, blocks: blocks, delivery: delivery, log: log, now: now}
}

// Execute は、伴うログイン状態だけを、無効にする。口を終わらせるのは、無効にした後である(ADR-0011)。
func (u *Logout) Execute(ctx context.Context, in inport.LogoutInput) error {
	op := &operation{log: u.log, name: "logout", at: u.now(), source: in.Source}

	session, err := authenticate(ctx, u.sessions, op, in.Token)
	if err != nil {
		return err
	}
	if err := u.sessions.DeleteSession(ctx, session.ID); err != nil {
		return op.fail("ログイン状態を無効にできなかった", err)
	}
	terminateSession(ctx, u.store, u.blocks, u.delivery, op, session.User, session.ID)
	return nil
}
