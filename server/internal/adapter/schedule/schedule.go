// Package schedule は、時間で、入力ポートの口を呼ぶ(入力側のアダプター)。
// import してよいのは、入力ポートだけである。
//
// 判定を、持たない。何を消すかは、ユースケースが決める。
package schedule

import (
	"context"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// Config は、Purger が使うもの。すべて、指定する。
type Config struct {
	PurgeExpired inport.PurgeExpired
	// Interval は、呼ぶ間隔。
	Interval time.Duration
}

// Purger は、PurgeExpired を、一定の間隔で呼ぶ。
type Purger struct {
	cfg Config
}

// NewPurger は、Purger を作る。
func NewPurger(cfg Config) *Purger { return &Purger{cfg: cfg} }

// Run は、始めた時と、以後、間隔ごとに呼ぶ。ctx が終わると、戻る。
func (p *Purger) Run(ctx context.Context) {
	ticker := time.NewTicker(p.cfg.Interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		// 失敗は、ユースケースが、記録している。次の回に、もう1度呼ぶ。
		_ = p.cfg.PurgeExpired.Execute(ctx, inport.PurgeExpiredInput{})
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
}
