package usecase

import (
	"context"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
)

// Housekeeper は、片付けのユースケースである。
// 期限に達したログイン状態による接続を閉じ、期限を過ぎたログイン状態と、登録、再設定、連絡先の変更の申し込みを消す。
// 操作を行う利用者は、居ない(「接続の終わりを受ける」と同じである)。
type Housekeeper struct {
	connections port.SessionConnections
	sessions    port.SessionStore
	signups     port.SignupStore
	resets      port.SecretResetStore
	changes     port.ContactChangeStore
	clock       port.Clock
	events      port.EventRecorder
}

// NewHousekeeper は、Housekeeper を作る。
func NewHousekeeper(connections port.SessionConnections, sessions port.SessionStore, signups port.SignupStore, resets port.SecretResetStore, changes port.ContactChangeStore, clock port.Clock, events port.EventRecorder) *Housekeeper {
	return &Housekeeper{connections: connections, sessions: sessions, signups: signups, resets: resets, changes: changes, clock: clock, events: events}
}

// Sweep は、片付けを、1回行う。どれかがエラーを返した場合は、そこで戻る。残りは、次の回で、やり直す。
// 削除は、何度行っても、同じ結果になる。
func (h *Housekeeper) Sweep(ctx context.Context) (err error) {
	a := begin(h.events, "sweep", "")
	defer a.finish(ctx, &err)

	now := h.clock.Now()
	h.connections.CloseExpired(ctx, now)
	if err := h.sessions.DeleteExpired(ctx, now); err != nil {
		return err
	}
	if err := h.signups.DeleteExpired(ctx, now); err != nil {
		return err
	}
	// 期限から、次の回まで(1分)のうちに消える(仕様「秘密を再設定する」「連絡先を変更する」の24時間以内)。
	if err := h.resets.DeleteExpired(ctx, now); err != nil {
		return err
	}
	return h.changes.DeleteExpired(ctx, now)
}
