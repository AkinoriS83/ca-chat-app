// Package memdelivery は、配信の宛先と、プレゼンスの状態を、メモリの中に保持する(出力側のアダプター)。
// import してよいのは、出力ポートと、ドメインである。
//
// 保持するのは、通信の接続ではなく、端末へ届ける口である(ADR-0005)。会話の参加関係と、ログイン状態の意味を、知らない。
// プレゼンスの状態は、登録の段階として持つ(ADR-0020)。数と、順を示す値は、数えて、進めて、返すだけであり、比べない。
// 時刻を、持たない。オンラインかどうかと、変わったかどうかは、判定しない。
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
	mu            sync.Mutex
	registrations map[outport.RegistrationID]registration
	// next は、次の登録に付ける値。
	next outport.RegistrationID
	// revision は、順を示す値。登録を変えるたびに、1つ進める。
	revision outport.Revision
}

// stage は、登録の段階。
type stage int

const (
	// registered は、登録した。届ける先にするが、数えない。
	registered stage = iota + 1
	// established は、成り立った。届ける先にし、数える。
	established
	// disconnected は、切れた。届ける先にせず、数える。
	disconnected
)

// receives は、届ける先にする段階であるかを返す。
func (s stage) receives() bool { return s == registered || s == established }

// counts は、数える段階であるかを返す。
func (s stage) counts() bool { return s == established || s == disconnected }

// registration は、1つの口の登録。
type registration struct {
	user    domain.UserID
	session domain.SessionID
	sink    outport.DeliverySink
	stage   stage
}

var _ outport.Delivery = (*Registry)(nil)

// New は、何も登録されていない Registry を作る。
func New() *Registry {
	return &Registry{registrations: make(map[outport.RegistrationID]registration)}
}

// Register は、口を、利用者と、ログイン状態に結び付け、登録した段階で加える。
func (r *Registry) Register(user domain.UserID, session domain.SessionID, sink outport.DeliverySink) outport.RegistrationID {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := r.next
	r.next++
	r.shift(user, func() {
		r.registrations[id] = registration{user: user, session: session, sink: sink, stage: registered}
	})
	return id
}

// Establish は、登録した段階の登録を、成り立った段階に進める。
func (r *Registry) Establish(id outport.RegistrationID) (outport.PresenceShift, bool) {
	return r.advance(id, registered, established)
}

// Disconnect は、成り立った段階の登録を、切れた段階に進める。
func (r *Registry) Disconnect(id outport.RegistrationID) (outport.PresenceShift, bool) {
	return r.advance(id, established, disconnected)
}

// advance は、from の段階の登録を、to の段階に進める。
func (r *Registry) advance(id outport.RegistrationID, from, to stage) (outport.PresenceShift, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reg, found := r.registrations[id]
	if !found || reg.stage != from {
		return outport.PresenceShift{}, false
	}
	return r.shift(reg.user, func() {
		reg.stage = to
		r.registrations[id] = reg
	}), true
}

// Remove は、登録を、段階に依らず、除く。
func (r *Registry) Remove(id outport.RegistrationID) (outport.PresenceShift, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reg, found := r.registrations[id]
	if !found {
		return outport.PresenceShift{}, false
	}
	return r.shift(reg.user, func() { delete(r.registrations, id) }), true
}

// Terminate は、session の登録を、すべて除いてから、届ける先であった口に、終わりを伝える。
//
// 排他を持ったまま、口を呼ばない。口が、登録を変える操作を呼んでも、止まらないようにするためである。Deliver も、同じである。
func (r *Registry) Terminate(session domain.SessionID) outport.PresenceShift {
	shift, targets := r.removeSession(session)
	for _, sink := range targets {
		sink.Terminate()
	}
	return shift
}

// removeSession は、session の登録を、すべて除き、届ける先であった口を返す。
func (r *Registry) removeSession(session domain.SessionID) (outport.PresenceShift, []outport.DeliverySink) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var (
		ids     []outport.RegistrationID
		user    domain.UserID
		targets []outport.DeliverySink
	)
	for id, reg := range r.registrations {
		if reg.session != session {
			continue
		}
		ids, user = append(ids, id), reg.user
		if reg.stage.receives() {
			targets = append(targets, reg.sink)
		}
	}
	if len(ids) == 0 {
		return outport.PresenceShift{Revision: r.revision}, nil
	}
	return r.shift(user, func() {
		for _, id := range ids {
			delete(r.registrations, id)
		}
	}), targets
}

// CountOf は、user の、数える登録の数と、その時点の、順を示す値を返す。
func (r *Registry) CountOf(user domain.UserID) (int, outport.Revision) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count(user), r.revision
}

// Deliver は、宛先の利用者の、届ける先である口へ渡す。
func (r *Registry) Deliver(recipients []domain.UserID, item outport.Delivered) {
	r.mu.Lock()
	var targets []outport.DeliverySink
	for _, reg := range r.registrations {
		if reg.stage.receives() && slices.Contains(recipients, reg.user) {
			targets = append(targets, reg.sink)
		}
	}
	r.mu.Unlock()

	for _, sink := range targets {
		sink.Deliver(item)
	}
}

// shift は、user の登録を、change で変え、順を示す値を進めて、前後の数とともに返す。排他を持って呼ぶ。
func (r *Registry) shift(user domain.UserID, change func()) outport.PresenceShift {
	before := r.count(user)
	change()
	r.revision++
	return outport.PresenceShift{Before: before, After: r.count(user), Revision: r.revision}
}

// count は、user の、数える登録の数を返す。排他を持って呼ぶ。
func (r *Registry) count(user domain.UserID) int {
	n := 0
	for _, reg := range r.registrations {
		if reg.user == user && reg.stage.counts() {
			n++
		}
	}
	return n
}
