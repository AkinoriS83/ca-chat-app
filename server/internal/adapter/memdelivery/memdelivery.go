// Package memdelivery は、配信の宛先を、メモリの中に保持する(出力側のアダプター)。
// import してよいのは、出力ポートと、ドメインである。
//
// 保持するのは、通信の接続ではなく、端末へ届ける口である(ADR-0005)。会話と、参加関係を、知らない。
// 単一のサーバーが、前提である。
package memdelivery

import (
	"sync"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Registry は、outport.Delivery を実装する。利用者ごとに、口の集まりを持つ。
type Registry struct {
	mu sync.Mutex
	// sinks は、利用者から、登録の番号と、口を引く。
	sinks map[domain.UserID]map[uint64]outport.MessageSink
	// next は、次の登録に付ける番号。
	next uint64
}

var _ outport.Delivery = (*Registry)(nil)

// New は、何も登録されていない Registry を作る。
func New() *Registry {
	return &Registry{sinks: make(map[domain.UserID]map[uint64]outport.MessageSink)}
}

// Register は、口を、利用者に結び付ける。同じ利用者に、複数の口を、登録できる。
// unregister は、その口だけを除く。何度呼んでもよい。
func (r *Registry) Register(user domain.UserID, sink outport.MessageSink) (unregister func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.next
	r.next++
	if r.sinks[user] == nil {
		r.sinks[user] = make(map[uint64]outport.MessageSink)
	}
	r.sinks[user][id] = sink
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.sinks[user], id)
		if len(r.sinks[user]) == 0 {
			delete(r.sinks, user)
		}
	}
}

// Deliver は、宛先の利用者に結び付いた、すべての口へ渡す。
//
// 排他を持ったまま、口を呼ばない。口が、登録と解除を呼んでも、止まらないようにするためである。
func (r *Registry) Deliver(recipients []domain.UserID, msg domain.Message) {
	r.mu.Lock()
	var targets []outport.MessageSink
	for _, user := range recipients {
		for _, sink := range r.sinks[user] {
			targets = append(targets, sink)
		}
	}
	r.mu.Unlock()

	for _, sink := range targets {
		sink.Deliver(msg)
	}
}
