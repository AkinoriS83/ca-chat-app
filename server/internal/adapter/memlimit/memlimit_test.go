package memlimit

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

var base = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

func limit(key string, max int) outport.Limit {
	return outport.Limit{Key: key, Window: time.Hour, Max: max}
}

func wantAllowed(t *testing.T, name string, got, want bool) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", name, got, want)
	}
}

// CMN-11: 回数ちょうどまで通り、次を拒否する。数えた時点から、期間ちょうどが過ぎると、その分だけ、通る。
func TestAllow(t *testing.T) {
	l := New()
	k := limit("a", 3)
	for i := range 3 {
		wantAllowed(t, "上限まで", l.Allow(base.Add(time.Duration(i)*time.Minute), k), true)
	}
	wantAllowed(t, "上限の次", l.Allow(base.Add(3*time.Minute), k), false)
	wantAllowed(t, "別の単位", l.Allow(base.Add(3*time.Minute), limit("b", 3)), true)
	wantAllowed(t, "1回目から、期間の直前", l.Allow(base.Add(time.Hour-time.Nanosecond), k), false)
	// 拒否した要求は、数えていない。1回目の分だけが、空く。
	wantAllowed(t, "1回目から、期間ちょうど", l.Allow(base.Add(time.Hour), k), true)
	wantAllowed(t, "2回目が、期間の中にある間", l.Allow(base.Add(time.Hour), k), false)
	wantAllowed(t, "2回目から、期間ちょうど", l.Allow(base.Add(time.Hour+time.Minute), k), true)
}

// CMN-11: 2つの単位の、どちらかが達していれば、拒否し、どちらにも数えない。順に依らない。
func TestAllowWithTwoLimits(t *testing.T) {
	l := New()
	source, contact := limit("source", 2), limit("contact", 1)
	wantAllowed(t, "1回目", l.Allow(base, source, contact), true)
	for range 3 {
		wantAllowed(t, "後の単位が、達している", l.Allow(base, source, contact), false)
		wantAllowed(t, "先の単位が、達している", l.Allow(base, contact, source), false)
	}
	// 送信元には、1回しか、数えていない。
	wantAllowed(t, "拒否した要求を、数えていない", l.Allow(base, source, limit("other", 1)), true)
	wantAllowed(t, "送信元の上限", l.Allow(base, source, limit("another", 1)), false)
	// 送信元の上限で拒否した要求は、もう一方にも、数えていない。
	wantAllowed(t, "もう一方にも、数えていない", l.Allow(base, limit("another", 1)), true)
}

// AUTH-21: 回数ちょうどまで通り、達している間は、拒否し、数えない。最後に数えた時点から、期間ちょうどで、0 に戻る。
func TestCountAttempt(t *testing.T) {
	l := New()
	k := outport.Limit{Key: "a", Window: 15 * time.Minute, Max: 5}
	last := base
	for i := range 5 {
		last = base.Add(time.Duration(i) * 14 * time.Minute) // 間が、期間に満たなければ、続けて数える
		wantAllowed(t, "上限まで", l.CountAttempt(last, k), true)
	}
	for _, after := range []time.Duration{0, time.Minute, 15*time.Minute - time.Nanosecond} {
		wantAllowed(t, "制限の間", l.CountAttempt(last.Add(after), k), false)
	}
	wantAllowed(t, "別の単位", l.CountAttempt(last, outport.Limit{Key: "b", Window: 15 * time.Minute, Max: 5}), true)
	// 制限の間の要求は、期間を延ばさない。過ぎた後は、0 から数える。
	reset := last.Add(15 * time.Minute)
	for range 5 {
		wantAllowed(t, "期間ちょうどの後", l.CountAttempt(reset, k), true)
	}
	wantAllowed(t, "再び達した後", l.CountAttempt(reset, k), false)
}

// AUTH-21: 上限に達していなくても、最後に数えた時点から、期間ちょうどで、0 に戻る。直前では、戻らない。
func TestCountAttemptResetsBelowMax(t *testing.T) {
	l := New()
	k := outport.Limit{Key: "a", Window: 15 * time.Minute, Max: 5}
	for range 4 {
		wantAllowed(t, "上限の手前まで", l.CountAttempt(base, k), true)
	}
	reset := base.Add(15 * time.Minute)
	for range 5 {
		wantAllowed(t, "期間ちょうどの後", l.CountAttempt(reset, k), true)
	}
	wantAllowed(t, "再び達した後", l.CountAttempt(reset, k), false)

	// 期間の直前に数えたものは、前の数に続く。
	before := outport.Limit{Key: "b", Window: 15 * time.Minute, Max: 5}
	for range 4 {
		wantAllowed(t, "上限の手前まで", l.CountAttempt(base, before), true)
	}
	last := base.Add(15*time.Minute - time.Nanosecond)
	wantAllowed(t, "期間の直前", l.CountAttempt(last, before), true)
	wantAllowed(t, "続けて数えて、達した後", l.CountAttempt(last, before), false)
}

// AUTH-21: Clear で、0 に戻る。その単位だけに効き、Allow が数えた数は、変えない。
func TestClear(t *testing.T) {
	l := New()
	a, b := limit("a", 1), limit("b", 1)
	l.CountAttempt(base, a)
	l.CountAttempt(base, b)
	l.Allow(base, a)
	l.Clear("a")
	l.Clear("数えていない単位")
	wantAllowed(t, "戻した単位", l.CountAttempt(base, a), true)
	wantAllowed(t, "別の単位", l.CountAttempt(base, b), false)
	wantAllowed(t, "Allow が数えた数", l.Allow(base, a), false)
}

// 時刻が、前後して届いても、最後に数えた時点を、戻さない。
func TestCountAttemptWithEarlierTime(t *testing.T) {
	l := New()
	k := limit("a", 2)
	l.CountAttempt(base.Add(time.Minute), k)
	l.CountAttempt(base, k)
	wantAllowed(t, "後の時刻から、期間の直前", l.CountAttempt(base.Add(time.Hour), k), false)
	wantAllowed(t, "後の時刻から、期間ちょうど", l.CountAttempt(base.Add(time.Hour+time.Minute), k), true)
}

// PRV-1: 期間を過ぎた記録を、操作が及ばない単位についても、除く。過ぎていない記録は、残す。
func TestPurge(t *testing.T) {
	l := New()
	l.Allow(base, limit("old", 3))
	l.Allow(base, limit("mixed", 2))
	l.Allow(base.Add(time.Minute), limit("mixed", 2))
	l.Allow(base, outport.Limit{Key: "long", Window: 2 * time.Hour, Max: 3})
	l.CountAttempt(base, limit("old", 3))
	l.CountAttempt(base.Add(time.Minute), limit("new", 1))

	l.Purge(base.Add(time.Hour - time.Nanosecond))
	if len(l.requests) != 3 || len(l.attempts) != 2 {
		t.Fatalf("過ぎていない記録が、除かれた: %d %d", len(l.requests), len(l.attempts))
	}
	l.Purge(base.Add(time.Hour))
	if _, ok := l.requests["old"]; ok || len(l.requests) != 2 {
		t.Errorf("Allow の記録が違う: %v", l.requests)
	}
	if got := len(l.requests["mixed"].times); got != 1 {
		t.Errorf("一部だけが過ぎた記録の数が違う: %d", got)
	}
	if _, ok := l.attempts["old"]; ok || len(l.attempts) != 1 {
		t.Errorf("CountAttempt の記録が違う: %v", l.attempts)
	}
	wantAllowed(t, "残した記録は、数に入る", l.CountAttempt(base.Add(time.Hour), limit("new", 1)), false)
	l.Purge(base.Add(3 * time.Hour))
	if len(l.requests) != 0 || len(l.attempts) != 0 {
		t.Errorf("記録が、残っている: %v %v", l.requests, l.attempts)
	}
}

// 同時の要求でも、回数を超えない。
func TestConcurrentCounting(t *testing.T) {
	l := New()
	k := limit("a", 5)
	var allowed, attempted atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if l.Allow(base, k) {
				allowed.Add(1)
			}
			if l.CountAttempt(base, k) {
				attempted.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 5 || attempted.Load() != 5 {
		t.Errorf("通した数が違う: %d、%d", allowed.Load(), attempted.Load())
	}
}
