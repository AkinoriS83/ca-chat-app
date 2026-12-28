package schedule

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
)

// fakePurge は、入力ポートの口の、偽の実装。呼ばれたことを、calls に流す。
type fakePurge struct {
	calls chan struct{}
	err   error
}

func (f *fakePurge) Execute(ctx context.Context, _ inport.PurgeExpiredInput) error {
	select {
	case f.calls <- struct{}{}:
	case <-ctx.Done():
	}
	return f.err
}

func waitCall(t *testing.T, calls <-chan struct{}) {
	t.Helper()
	select {
	case <-calls:
	case <-time.After(10 * time.Second):
		t.Fatal("呼ばれない")
	}
}

// 始めた時に、間隔を待たずに呼び、ctx が終わると、戻る。
func TestRunCallsAtStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	purge := &fakePurge{calls: make(chan struct{}, 1)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		NewPurger(Config{PurgeExpired: purge, Interval: time.Hour}).Run(ctx)
	}()
	waitCall(t, purge.calls)
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("ctx が終わっても、戻らない")
	}
	if len(purge.calls) != 0 {
		t.Errorf("ctx が終わった後に、呼んだ")
	}
}

// 間隔ごとに呼ぶ。失敗しても、次の回に、もう1度呼ぶ。
func TestRunCallsAtIntervals(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	purge := &fakePurge{calls: make(chan struct{}), err: errors.New("失敗")}
	go NewPurger(Config{PurgeExpired: purge, Interval: time.Millisecond}).Run(ctx)
	for range 3 {
		waitCall(t, purge.calls)
	}
}

// 始める前に、ctx が終わっていれば、呼ばない。
func TestRunDoesNotCallAfterEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	purge := &fakePurge{calls: make(chan struct{}, 1)}
	NewPurger(Config{PurgeExpired: purge, Interval: time.Millisecond}).Run(ctx)
	if len(purge.calls) != 0 {
		t.Errorf("呼んだ")
	}
}
