// Package memdelivery は、配信の宛先を、メモリの中に保持する(出力側のアダプター)。
// import してよいのは、出力ポートと、ドメインである。
//
// 保持するのは、通信の接続ではなく、端末へ届ける口である(ADR-0005)。会話の参加関係と、ログイン状態の意味を、知らない。
// 単一のサーバーが、前提である。
package memdelivery

import (
	"slices"
	"sync"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// Registry は、outport.Delivery を実装する。登録の集まりを持つ。
type Registry struct {
	mu sync.Mutex
	// registrations は、登録の番号から、登録を引く。
	registrations map[uint64]registration
	// next は、次の登録に付ける番号。
	next uint64
}

// registration は、1つの口の登録。
type registration struct {
	user    domain.UserID
	session domain.SessionID
	sink    outport.MessageSink
}

var _ outport.Delivery = (*Registry)(nil)

// New は、何も登録されていない Registry を作る。
func New() *Registry { return &Registry{registrations: make(map[uint64]registration)} }

// Register は、口を、利用者と、ログイン状態に結び付ける。unregister は、その口だけを除く。何度呼んでもよい。
func (r *Registry) Register(user domain.UserID, session domain.SessionID, sink outport.MessageSink) (unregister func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.next
	r.next++
	r.registrations[id] = registration{user: user, session: session, sink: sink}
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		delete(r.registrations, id)
	}
}

// Deliver は、宛先の利用者に結び付いた、すべての口へ渡す。
//
// 排他を持ったまま、口を呼ばない。口が、登録と解除を呼んでも、止まらないようにするためである。Terminate も、同じである。
func (r *Registry) Deliver(recipients []domain.UserID, conv domain.Conversation, msg domain.Message) {
	r.mu.Lock()
	var targets []outport.MessageSink
	for _, reg := range r.registrations {
		if slices.Contains(recipients, reg.user) {
			targets = append(targets, reg.sink)
		}
	}
	r.mu.Unlock()

	for _, sink := range targets {
		sink.Deliver(conv, msg)
	}
}

// Terminate は、session に結び付いた口を、すべて除いてから、それぞれに、終わりを伝える。
func (r *Registry) Terminate(session domain.SessionID) {
	r.mu.Lock()
	var targets []outport.MessageSink
	for id, reg := range r.registrations {
		if reg.session == session {
			targets = append(targets, reg.sink)
			delete(r.registrations, id)
		}
	}
	r.mu.Unlock()

	for _, sink := range targets {
		sink.Terminate()
	}
}
