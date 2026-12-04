// Package schedule は、ユースケースを、一定の間隔で呼ぶ adapter である。ユースケースを呼ぶ(ADR-005)。
// 相手は、時間の経過である。呼ぶのは、片付けと、プレゼンスの猶予の確認と、案内を送る手順である。
package schedule

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/usecase"
)

// Interval は、片付けの間隔である。設定には、しない。
const Interval = time.Minute

// PresenceInterval は、プレゼンスの猶予を確かめる間隔である(ADR-039)。猶予が過ぎてから、オフラインと
// するまでの遅れ(1秒以内。「プレゼンス」の仕様「オンラインの判定」)と、組になる値である。設定には、しない。
// サーバーが、途絶えた接続を検知するまでの時間(wsaccept.PingInterval と wsaccept.PongWait の和)との和を、
// 30秒以内にする。2つの adapter の定数にまたがるため、cmd/server のテストが確かめる。
const PresenceInterval = time.Second

// NoticeInterval は、案内を送る手順を行う間隔である(ADR-043)。案内が届くまでの遅れ(1秒以内)と、組になる値である。
// 設定には、しない。
const NoticeInterval = time.Second

// Runner は、ユースケースを、起動の直後と、以後、一定の間隔で呼ぶ。
type Runner struct {
	call     func(ctx context.Context) error
	interval time.Duration
}

// NewRunner は、片付けを呼ぶ Runner を作る。受け取るのは、ユースケースだけである。
func NewRunner(housekeeper *usecase.Housekeeper) *Runner {
	return &Runner{call: housekeeper.Sweep, interval: Interval}
}

// NewPresenceRunner は、プレゼンスの猶予を確かめるユースケースを呼ぶ Runner を作る。
// main は、片付けの Runner とは別に、もう1つ起動する(間隔が異なるためである)。
func NewPresenceRunner(watcher *usecase.PresenceWatcher) *Runner {
	return &Runner{call: watcher.Check, interval: PresenceInterval}
}

// NewNoticeRunner は、案内を送るユースケースを呼ぶ Runner を作る。Dispatch は、エラーを返さない(失敗は、
// 申し込みごとに記録済みである)ため、呼ぶ関数に包む。
func NewNoticeRunner(dispatcher *usecase.NoticeDispatcher) *Runner {
	return &Runner{call: func(ctx context.Context) error {
		dispatcher.Dispatch(ctx)
		return nil
	}, interval: NoticeInterval}
}

// Run は、ユースケースを、すぐに1回呼び、以後、間隔ごとに呼ぶ。ctx が取り消されると、戻る。
// ユースケースが返したエラーは、ユースケースが記録する(ADR-021)。ここでは、次の回を待つ。
func (r *Runner) Run(ctx context.Context) {
	_ = r.call(ctx)

	ticker := time.NewTicker(r.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = r.call(ctx)
		}
	}
}
