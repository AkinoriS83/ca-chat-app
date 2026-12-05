// Package noticequeue は、案内を待つ申し込みを、サーバーのメモリに預かる adapter である。port.PendingNotices を
// 実装する(ADR-043)。
//
// 預かった申し込みは、1つのサーバーの中だけで保持する状態である(RL-39)。サーバーを止めると、失われる(ADR-043 の Consequences)。
// 時刻は、読まない(受け付けた時刻は、申し込みが運ぶ)。
package noticequeue

import (
	"context"
	"sync"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// Capacity は、預かる数の上限である(ADR-043)。想定規模(利用者数十人)が、同じ1秒のうちに、1件ずつ申し込んでも
// 収まる数として定めた(根拠となる計測は、ない)。設定には、しない。
const Capacity = 100

// Queue は、案内を待つ申し込みを、預かった順に持つ。
type Queue struct {
	mu       sync.Mutex
	pending  []domain.PendingNotice
	capacity int
}

// NewQueue は、上限を Capacity とする Queue を作る。
func NewQueue() *Queue {
	return newQueue(Capacity)
}

// newQueue は、上限を指定して、Queue を作る。テストが、小さな上限を渡す。
func newQueue(capacity int) *Queue {
	return &Queue{capacity: capacity}
}

var _ port.PendingNotices = (*Queue)(nil)

// Hold は、申し込みを預かる。預かる数が、上限に達していれば、預からずに、偽を返す。
func (q *Queue) Hold(_ context.Context, notice domain.PendingNotice) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) >= q.capacity {
		return false
	}
	q.pending = append(q.pending, notice)
	return true
}

// Take は、預かった順に、1件を取り出す。なければ、偽を返す。
func (q *Queue) Take(_ context.Context) (domain.PendingNotice, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.pending) == 0 {
		return domain.PendingNotice{}, false
	}
	notice := q.pending[0]
	// 取り出した要素を、残さない(連絡先を、参照から外す)。
	q.pending[0] = domain.PendingNotice{}
	q.pending = q.pending[1:]
	return notice, true
}
