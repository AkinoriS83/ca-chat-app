// Package wsdelivery は、配信を行う adapter である。
// port.MessageDelivery、port.ConnectionRegistry、port.SessionConnections、port.PresenceTracker、
// port.PresenceDelivery を実装する(ADR-005、ADR-014、ADR-039、ADR-040)。
//
// 接続中の端末、配信の宛先、接続とログイン状態の対応、プレゼンスの判定に要る状態は、
// このパッケージだけが持つ(PERF-3、WS-35、RL-39、PS-18)。domain の型を、通信の形式に変換し、接続への
// 書き込み口に渡す。WebSocket のライブラリは、使わない。
//
// ログイン状態が有効かどうかは、保持したログイン状態の ValidAt で、終わった接続を数えるかどうかは、
// domain.CountsAfterEnd で判定する。期限と猶予を、自分では比べない。ポートを実装する adapter が、
// domain の判定を呼ぶ例外である(ADR-020)。時刻は、自分では読まず、ポートの引数で受ける。
package wsdelivery

import (
	"context"
	"encoding/json"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/openapi"
)

// Hub は、接続中の端末を保持し、配信する。プレゼンスを判定する。
//
// 利用者は、保たれている接続か、猶予の間にある接続を、1つ以上持つ間、オンラインである。判定した状態は、
// ポートの操作の中でだけ改め、改めた利用者を、届け終えていない利用者に加える(ADR-039)。
type Hub struct {
	logger *slog.Logger

	mu        sync.Mutex
	sessions  map[port.ConnectionSink]domain.Session // 書き込み口ごとの、ログイン状態(利用者、識別子、期限)
	byUser    map[domain.UserID]map[port.ConnectionSink]struct{}
	bySession map[domain.SessionID]map[port.ConnectionSink]struct{}

	// ended は、猶予の間にある接続である。ログイン状態ごとに、最も新しい、終わった時刻だけを持つ。
	// 同じログイン状態の接続は、期限と、無効になる時点が同じであり、数えるかどうかは、最も新しい時刻で決まる。
	// 接続と切断を繰り返されても、持つ量が、ログイン状態の数を超えない(ADR-039)。
	ended map[domain.SessionID]endedConnection
	// online は、オンラインと判定している利用者である。
	online map[domain.UserID]struct{}
	// undelivered は、判定した状態が変わった後、Announce が、まだ呼ばれていない利用者である。日時は、持たない。
	undelivered map[domain.UserID]struct{}
}

// endedConnection は、猶予の間にある接続の、ログイン状態と、終わった時刻である。
type endedConnection struct {
	session domain.Session
	at      time.Time
}

// NewHub は、Hub を作る。
func NewHub(logger *slog.Logger) *Hub {
	return &Hub{
		logger:      logger,
		sessions:    map[port.ConnectionSink]domain.Session{},
		byUser:      map[domain.UserID]map[port.ConnectionSink]struct{}{},
		bySession:   map[domain.SessionID]map[port.ConnectionSink]struct{}{},
		ended:       map[domain.SessionID]endedConnection{},
		online:      map[domain.UserID]struct{}{},
		undelivered: map[domain.UserID]struct{}{},
	}
}

var (
	_ port.MessageDelivery    = (*Hub)(nil)
	_ port.ConnectionRegistry = (*Hub)(nil)
	_ port.SessionConnections = (*Hub)(nil)
	_ port.PresenceTracker    = (*Hub)(nil)
	_ port.PresenceDelivery   = (*Hub)(nil)
)

// Register は、接続を、ログイン状態による、利用者の端末として登録する。
// その利用者が、オフラインであった場合は、オンラインとし、真を返す。
// 既に登録されている書き込み口を、登録し直した場合、前の登録は、Cancel と同じに扱う。
func (h *Hub) Register(_ context.Context, session domain.Session, sink port.ConnectionSink) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.cancelLocked(sink)
	h.sessions[sink] = session
	addTo(h.byUser, session.UserID, sink)
	addTo(h.bySession, session.ID, sink)
	return h.judgeLocked(session.UserID) == becameOnline
}

// Unregister は、接続の終わりである。その接続を、now から、猶予の間にある接続とする。判定した状態は、変わらない。
// 登録されていない接続(既に閉じて、登録を解いたもの)には、何もしない。
// ログイン状態の期限を、既に過ぎている接続も、猶予の間にある接続とする。次の Expire が、除く。
func (h *Hub) Unregister(_ context.Context, sink port.ConnectionSink, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()

	session, ok := h.removeLocked(sink)
	if !ok {
		return
	}
	if prev, ok := h.ended[session.ID]; !ok || now.After(prev.at) {
		h.ended[session.ID] = endedConnection{session: session, at: now}
	}
}

// Cancel は、登録の取り消しである。接続を、猶予に入れずに、数えなくする(ADR-039)。
func (h *Hub) Cancel(_ context.Context, sink port.ConnectionSink) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.cancelLocked(sink)
}

func (h *Hub) cancelLocked(sink port.ConnectionSink) {
	if session, ok := h.removeLocked(sink); ok {
		h.judgeLocked(session.UserID)
	}
}

// CloseBySession は、そのログイン状態による接続のすべてに、ログイン状態が無効になったことを伝えて、
// 閉じ、登録を解く。閉じた接続は、配信の宛先から外れる(RL-18)。そのログイン状態による、猶予の間にある接続も、
// 数えなくする(PS-05)。オフラインになった利用者を返す。
func (h *Hub) CloseBySession(_ context.Context, id domain.SessionID) []domain.UserID {
	h.mu.Lock()
	defer h.mu.Unlock()

	users := map[domain.UserID]struct{}{}
	for sink := range h.bySession[id] {
		users[h.sessions[sink].UserID] = struct{}{}
		sink.CloseSessionEnded()
		h.removeLocked(sink)
	}
	if e, ok := h.ended[id]; ok {
		users[e.session.UserID] = struct{}{}
		delete(h.ended, id)
	}

	var wentOffline []domain.UserID
	for user := range users {
		if h.judgeLocked(user) == becameOffline {
			wentOffline = append(wentOffline, user)
		}
	}
	slices.Sort(wentOffline)
	return wentOffline
}

// CloseExpired は、now の時点で、期限を過ぎたログイン状態による接続に、同じことを行う。
// これによる変化は、次の Expire が、届け終えていない利用者として渡す(ADR-039)。
// 猶予の間にある接続は、Expire が除く。
func (h *Hub) CloseExpired(_ context.Context, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for sink, session := range h.sessions {
		if !session.ValidAt(now) {
			h.endLocked(sink)
		}
	}
}

// Expire は、now の時点で、猶予が過ぎた接続と、ログイン状態の期限を過ぎた、猶予の間にある接続を、数えなくする。
// 届け終えていない利用者(この回に変わった利用者を含む)の、すべてを、識別子の順に返す。
func (h *Hub) Expire(_ context.Context, now time.Time) []domain.UserID {
	h.mu.Lock()
	defer h.mu.Unlock()

	for id, e := range h.ended {
		if !e.session.ValidAt(now) || !domain.CountsAfterEnd(e.at, now) {
			delete(h.ended, id)
			h.judgeLocked(e.session.UserID)
		}
	}

	undelivered := make([]domain.UserID, 0, len(h.undelivered))
	for user := range h.undelivered {
		undelivered = append(undelivered, user)
	}
	slices.Sort(undelivered)
	return undelivered
}

// Lookup は、users のそれぞれの、判定した状態を、同じ順で返す。
func (h *Hub) Lookup(_ context.Context, users []domain.User) []domain.Presence {
	h.mu.Lock()
	defer h.mu.Unlock()

	presences := make([]domain.Presence, len(users))
	for i, user := range users {
		_, online := h.online[user.ID]
		presences[i] = domain.Presence{User: user, Online: online}
	}
	return presences
}

// endLocked は、接続に、ログイン状態が無効になったことを伝えて、閉じ、登録を解く。猶予には、入れない。
func (h *Hub) endLocked(sink port.ConnectionSink) {
	sink.CloseSessionEnded()
	if session, ok := h.removeLocked(sink); ok {
		h.judgeLocked(session.UserID)
	}
}

// removeLocked は、接続の登録を解き、そのログイン状態を返す。判定した状態は、改めない。
func (h *Hub) removeLocked(sink port.ConnectionSink) (domain.Session, bool) {
	session, ok := h.sessions[sink]
	if !ok {
		return domain.Session{}, false
	}
	delete(h.sessions, sink)
	removeFrom(h.byUser, session.UserID, sink)
	removeFrom(h.bySession, session.ID, sink)
	return session, true
}

// judgement は、判定した状態を改めた結果である。
type judgement int

const (
	unchanged judgement = iota
	becameOnline
	becameOffline
)

// judgeLocked は、利用者の、数える接続の有無から、判定した状態を改める。変わった場合は、
// 届け終えていない利用者に加える。
func (h *Hub) judgeLocked(user domain.UserID) judgement {
	counted := len(h.byUser[user]) > 0
	if !counted {
		for _, e := range h.ended {
			if e.session.UserID == user {
				counted = true
				break
			}
		}
	}
	_, wasOnline := h.online[user]
	switch {
	case counted && !wasOnline:
		h.online[user] = struct{}{}
	case !counted && wasOnline:
		delete(h.online, user)
	default:
		return unchanged
	}
	h.undelivered[user] = struct{}{}
	if counted {
		return becameOnline
	}
	return becameOffline
}

func addTo[K comparable](index map[K]map[port.ConnectionSink]struct{}, key K, sink port.ConnectionSink) {
	sinks, ok := index[key]
	if !ok {
		sinks = map[port.ConnectionSink]struct{}{}
		index[key] = sinks
	}
	sinks[sink] = struct{}{}
}

func removeFrom[K comparable](index map[K]map[port.ConnectionSink]struct{}, key K, sink port.ConnectionSink) {
	delete(index[key], sink)
	if len(index[key]) == 0 {
		delete(index, key)
	}
}

// Deliver は、メッセージを、participants がアプリを開いている端末のすべてに届ける。
// 送信待ちの列に加えるまでを、呼び出しの中で終える。端末への書き込みは、待たない。
// 列に加えられなかった端末の接続は、閉じる。登録は、受け付けの adapter が、接続の終わりとして解く。
// now の時点で、期限を過ぎたログイン状態による接続には、届けずに、閉じる(RL-18)。
func (h *Hub) Deliver(_ context.Context, now time.Time, participants []domain.User, msg domain.Message) {
	data, ok := encodeMessageEvent(participants, msg)
	if !ok {
		h.logger.Error("delivery skipped", "reason", "message_not_encodable")
		return
	}

	// Send と Close は、どちらも待たないため、排他の制御を保ったまま呼ぶ。
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, participant := range participants {
		h.sendLocked(now, participant.ID, data)
	}
}

// sendLocked は、利用者の、登録されている接続のすべてに、1通を、送信待ちの列に加える。
// now の時点で、期限を過ぎたログイン状態による接続には、届けずに、閉じる(RL-18)。猶予には、入れない。
// 列に加えられなかった接続は、閉じる。登録は、受け付けの adapter が、接続の終わりとして解く。
func (h *Hub) sendLocked(now time.Time, user domain.UserID, data []byte) {
	for sink := range h.byUser[user] {
		if !h.sessions[sink].ValidAt(now) {
			h.endLocked(sink)
			continue
		}
		if !sink.Send(data) {
			sink.Close()
		}
	}
}

// Announce は、subject の、列に加える時点の、判定した状態を、recipients の、登録されている接続に届け、
// subject を、届け終えたものとする。recipients が空でも、届け終えたものとする(ADR-039、ADR-040)。
// 状態を読み、列に加えるまでを、排他の制御の中で行う。
func (h *Hub) Announce(_ context.Context, now time.Time, subject domain.User, recipients []domain.User) {
	h.mu.Lock()
	defer h.mu.Unlock()

	delete(h.undelivered, subject.ID)
	if len(recipients) == 0 {
		return
	}
	data, ok := h.encodePresenceLocked(subject)
	if !ok {
		h.logger.Error("delivery skipped", "reason", "presence_not_encodable")
		return
	}
	for _, recipient := range recipients {
		h.sendLocked(now, recipient.ID, data)
	}
}

// Introduce は、会話の成立のときの配信である。a の接続に、b の状態を、b の接続に、a の状態を届ける。
// 届け終えたものとは、しない(ADR-039)。
func (h *Hub) Introduce(_ context.Context, now time.Time, a, b domain.User) {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, pair := range [][2]domain.User{{a, b}, {b, a}} {
		recipient, subject := pair[0], pair[1]
		data, ok := h.encodePresenceLocked(subject)
		if !ok {
			h.logger.Error("delivery skipped", "reason", "presence_not_encodable")
			continue
		}
		h.sendLocked(now, recipient.ID, data)
	}
}

// encodePresenceLocked は、subject の、判定した状態を運ぶ、PresenceEvent の JSON を組み立てる。
// 識別名と、オンラインかどうかだけを含める(PS-13)。
func (h *Hub) encodePresenceLocked(subject domain.User) ([]byte, bool) {
	_, online := h.online[subject.ID]
	data, err := json.Marshal(openapi.PresenceEvent{
		Type:     openapi.PresenceEventTypePresence,
		Presence: openapi.Presence{Handle: subject.Handle.String(), Online: online},
	})
	if err != nil {
		return nil, false
	}
	return data, true
}

// encodeMessageEvent は、MessageEvent の JSON を組み立てる。参加者2人の、識別名と表示名を含める(ADR-032)。
// 送信者が、participants の中に居ない場合は、ok に false を返す。
func encodeMessageEvent(participants []domain.User, msg domain.Message) (data []byte, ok bool) {
	message, ok := toMessage(participants, msg)
	if !ok {
		return nil, false
	}
	// 参加者2人の、識別名と表示名。message.participants と、同じ2人、同じ順(識別名の昇順)とする(ADR-032)。
	profiles := []openapi.UserProfile{
		{Handle: participants[0].Handle.String(), DisplayName: participants[0].DisplayName.String()},
		{Handle: participants[1].Handle.String(), DisplayName: participants[1].DisplayName.String()},
	}
	if profiles[0].Handle > profiles[1].Handle {
		profiles[0], profiles[1] = profiles[1], profiles[0]
	}
	data, err := json.Marshal(openapi.MessageEvent{
		Type:                openapi.MessageEventTypeMessage,
		Message:             message,
		ParticipantProfiles: profiles,
	})
	if err != nil {
		return nil, false
	}
	return data, true
}

// toMessage は、domain のメッセージを、通信の形式に変換する。
// 同じ変換が、HTTP の操作を受ける adapter(httpapi)にもある。2つの adapter は、互いに import できない
// ためである。食い違いは、サーバーの振る舞いのテストで検出する(ADR-005 の Consequences)。
func toMessage(participants []domain.User, msg domain.Message) (openapi.Message, bool) {
	if len(participants) != 2 {
		return openapi.Message{}, false
	}

	var sender *domain.User
	for i := range participants {
		if participants[i].ID == msg.SenderID {
			sender = &participants[i]
		}
	}
	if sender == nil {
		return openapi.Message{}, false
	}

	// participants は、識別名の昇順とする。
	handles := []string{participants[0].Handle.String(), participants[1].Handle.String()}
	if handles[0] > handles[1] {
		handles[0], handles[1] = handles[1], handles[0]
	}

	return openapi.Message{
		Participants: handles,
		Seq:          msg.Seq,
		Sender:       openapi.UserProfile{Handle: sender.Handle.String(), DisplayName: sender.DisplayName.String()},
		SendId:       msg.SendID.String(),
		Body:         msg.Body.String(),
		SentAt:       msg.SentAt.UTC(),
	}, true
}
