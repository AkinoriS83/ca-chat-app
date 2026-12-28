// Package memlimit は、頻度の上限と、連続した失敗の計数を、メモリの中に保持する(出力側のアダプター。ADR-0015)。
// import してよいのは、出力ポートと、ドメインである。
//
// 期間、回数、時刻は、呼び出す側が渡す。値と、時計を、持たない(ADR-0014)。単位(Key)を、記録(ログ)に書かない。
// 単一のサーバーが、前提である。
package memlimit

import (
	"slices"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Limiter は、outport.Limiter を実装する。
type Limiter struct {
	// mu は、確かめることと、数えることを、割り込まれずに行うための排他。
	mu sync.Mutex
	// requests は、Allow が数えた時刻。空の記録は、残さない。
	requests map[string]requests
	// attempts は、CountAttempt が数えた数。
	attempts map[string]attempts
}

// requests は、1つの単位について、数えた時刻の並び。期間は、Purge が使う。
type requests struct {
	times  []time.Time
	window time.Duration
}

// attempts は、1つの単位について、連続して数えた数と、最後に数えた時刻。
type attempts struct {
	count  int
	last   time.Time
	window time.Duration
}

var _ outport.Limiter = (*Limiter)(nil)

// New は、何も数えていない Limiter を作る。
func New() *Limiter {
	return &Limiter{requests: make(map[string]requests), attempts: make(map[string]attempts)}
}

// Allow は、すべての単位が、上限に達していなければ、すべてに、1回数える。
func (l *Limiter) Allow(now time.Time, limits ...outport.Limit) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, limit := range limits {
		l.dropOldRequests(limit.Key, limit.Window, now)
		if len(l.requests[limit.Key].times) >= limit.Max {
			return false
		}
	}
	for _, limit := range limits {
		times := l.requests[limit.Key].times
		l.requests[limit.Key] = requests{times: append(times, now), window: limit.Window}
	}
	return true
}

// CountAttempt は、上限に達していなければ、1回数える。達している間は、最後に数えた時刻も、変えない。
func (l *Limiter) CountAttempt(now time.Time, limit outport.Limit) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.attempts[limit.Key]
	if elapsed(a.last, limit.Window, now) {
		a = attempts{}
	}
	if a.count >= limit.Max {
		return false
	}
	// 同時の要求では、時刻を取った順と、数える順が、逆になりうる。最後の時刻を、戻さない。
	if now.After(a.last) {
		a.last = now
	}
	l.attempts[limit.Key] = attempts{count: a.count + 1, last: a.last, window: limit.Window}
	return true
}

// Clear は、CountAttempt が数えた数を、0 に戻す。
func (l *Limiter) Clear(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}

// Purge は、期間を過ぎた記録を、すべての単位について、除く。
func (l *Limiter) Purge(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, r := range l.requests {
		l.dropOldRequests(key, r.window, now)
	}
	for key, a := range l.attempts {
		if elapsed(a.last, a.window, now) {
			delete(l.attempts, key)
		}
	}
}

// dropOldRequests は、1つの単位について、期間を過ぎた時刻を除く。残らなければ、記録ごと除く。mu を持って呼ぶ。
func (l *Limiter) dropOldRequests(key string, window time.Duration, now time.Time) {
	r, ok := l.requests[key]
	if !ok {
		return
	}
	r.times = slices.DeleteFunc(r.times, func(at time.Time) bool { return elapsed(at, window, now) })
	if len(r.times) == 0 {
		delete(l.requests, key)
		return
	}
	l.requests[key] = r
}

// elapsed は、at から、期間が過ぎたかを返す。期間ちょうどは、過ぎたものとする。
func elapsed(at time.Time, window time.Duration, now time.Time) bool {
	return !now.Before(at.Add(window))
}
