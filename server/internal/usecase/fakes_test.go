package usecase

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// テストで使う、利用者と、会話。
const (
	// 利用者を識別する値。識別名(alice など)とは、異なる。
	alice domain.UserID = "id-alice"
	bob   domain.UserID = "id-bob"
	carol domain.UserID = "id-carol"

	convAliceBob = "11111111-1111-4111-8111-111111111111"
	convBobCarol = "22222222-2222-4222-8222-222222222222"
	convUnknown  = "99999999-9999-4999-8999-999999999999"
	sendID1      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

var errInjected = errors.New("注入した失敗")

// eventsMu は、呼ばれた操作の並びを守る。同時の要求と、切り離した処理からも、呼ばれるためである。
var eventsMu sync.Mutex

// noteEvent は、呼ばれた操作を、順に覚える。
func noteEvent(events *[]string, name string) {
	eventsMu.Lock()
	defer eventsMu.Unlock()
	*events = append(*events, name)
}

// fakeStore は、出力ポート MessageStore の、偽の実装。呼ばれた操作と、引数を覚える。
type fakeStore struct {
	events *[]string

	convs   []domain.Conversation
	findErr error

	saveResult  *domain.Message // nil の場合は、draft から作る
	saveCreated bool
	saveErr     error
	savedPair   domain.Pair
	savedDraft  domain.Draft

	historyMsgs        []domain.Message
	historyMore        bool
	historyAnchorFound bool
	historyErr         error
	historyID          domain.ConversationID
	historyBefore      *domain.Position
	historyLimit       int

	listed      []domain.ListedConversation
	listedMore  bool
	listedErr   error
	listedUser  domain.UserID
	listedAfter *domain.ListPosition
	listedLimit int

	lastSentAt    time.Time // ゼロ値の場合は、メッセージがない
	lastSentAtErr error
	lastSentAtID  domain.ConversationID

	partnersErr    error
	establishedErr error
}

func (f *fakeStore) FindByPair(_ context.Context, pair domain.Pair) (domain.Conversation, bool, error) {
	noteEvent(f.events, "FindByPair")
	if f.findErr != nil {
		return domain.Conversation{}, false, f.findErr
	}
	for _, conv := range f.convs {
		if conv.Pair == pair {
			return conv, true, nil
		}
	}
	return domain.Conversation{}, false, nil
}

func (f *fakeStore) Find(_ context.Context, id domain.ConversationID) (domain.Conversation, bool, error) {
	noteEvent(f.events, "Find")
	if f.findErr != nil {
		return domain.Conversation{}, false, f.findErr
	}
	for _, conv := range f.convs {
		if conv.ID == id {
			return conv, true, nil
		}
	}
	return domain.Conversation{}, false, nil
}

func (f *fakeStore) Save(_ context.Context, pair domain.Pair, draft domain.Draft) (domain.Message, bool, error) {
	noteEvent(f.events, "Save")
	f.savedPair, f.savedDraft = pair, draft
	if f.saveErr != nil {
		return domain.Message{}, false, f.saveErr
	}
	if f.saveResult != nil {
		return *f.saveResult, f.saveCreated, nil
	}
	return domain.Message{
		Conversation: domain.RestoreConversationID(convAliceBob),
		Position:     1,
		Sender:       draft.Sender,
		Body:         draft.Body,
		SentAt:       draft.SentAt,
	}, f.saveCreated, nil
}

func (f *fakeStore) History(_ context.Context, id domain.ConversationID, before *domain.Position, limit int) ([]domain.Message, bool, bool, error) {
	noteEvent(f.events, "History")
	f.historyID, f.historyBefore, f.historyLimit = id, before, limit
	return f.historyMsgs, f.historyMore, f.historyAnchorFound, f.historyErr
}

func (f *fakeStore) ListByParticipant(_ context.Context, user domain.UserID, after *domain.ListPosition, limit int) ([]domain.ListedConversation, bool, error) {
	noteEvent(f.events, "ListByParticipant")
	f.listedUser, f.listedAfter, f.listedLimit = user, after, limit
	return f.listed, f.listedMore, f.listedErr
}

func (f *fakeStore) LastSentAt(_ context.Context, id domain.ConversationID) (time.Time, bool, error) {
	noteEvent(f.events, "LastSentAt")
	f.lastSentAtID = id
	return f.lastSentAt, !f.lastSentAt.IsZero(), f.lastSentAtErr
}

// PartnersOf は、convs から、相手を返す。中断された文脈では、失敗する。
func (f *fakeStore) PartnersOf(ctx context.Context, user domain.UserID) ([]domain.UserID, error) {
	noteEvent(f.events, "PartnersOf")
	if f.partnersErr != nil {
		return nil, f.partnersErr
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var partners []domain.UserID
	for _, conv := range f.convs {
		if conv.Pair.Includes(user) {
			partners = append(partners, conv.Pair.Other(user))
		}
	}
	return partners, nil
}

// EstablishedAmong は、others のうち、convs の会話を共有する利用者を返す。
func (f *fakeStore) EstablishedAmong(_ context.Context, user domain.UserID, others []domain.UserID) ([]domain.UserID, error) {
	noteEvent(f.events, "EstablishedAmong")
	if f.establishedErr != nil {
		return nil, f.establishedErr
	}
	var established []domain.UserID
	for _, conv := range f.convs {
		if conv.Pair.Includes(user) && slices.Contains(others, conv.Pair.Other(user)) {
			established = append(established, conv.Pair.Other(user))
		}
	}
	return established, nil
}

// fakeBlock は、fakeBlocks の、1つのブロック。
type fakeBlock struct {
	blocker, blocked domain.UserID
	at               time.Time
}

// fakeBlocks は、出力ポート Blocks の、偽の実装。呼ばれた操作を覚える。errs は、操作の名前ごとの、注入する失敗である。
type fakeBlocks struct {
	events *[]string
	errs   map[string]error

	// blocks は、保管しているブロック。一覧は、後に加えたものから返す。
	blocks []fakeBlock

	listedMore  bool
	listedAfter *domain.BlockListPosition
	listedLimit int
}

func (f *fakeBlocks) called(name string) error {
	noteEvent(f.events, name)
	return f.errs[name]
}

// index は、ブロックの位置を返す。ない場合は、-1 である。
func (f *fakeBlocks) index(blocker, blocked domain.UserID) int {
	return slices.IndexFunc(f.blocks, func(b fakeBlock) bool { return b.blocker == blocker && b.blocked == blocked })
}

func (f *fakeBlocks) Block(_ context.Context, blocker, blocked domain.UserID, at time.Time) error {
	if err := f.called("Block"); err != nil {
		return err
	}
	if f.index(blocker, blocked) < 0 {
		f.blocks = append(f.blocks, fakeBlock{blocker, blocked, at})
	}
	return nil
}

func (f *fakeBlocks) Unblock(_ context.Context, blocker, blocked domain.UserID) (bool, error) {
	if err := f.called("Unblock"); err != nil {
		return false, err
	}
	i := f.index(blocker, blocked)
	if i < 0 {
		return false, nil
	}
	f.blocks = slices.Delete(f.blocks, i, i+1)
	return true, nil
}

func (f *fakeBlocks) ListBlocked(_ context.Context, blocker domain.UserID, after *domain.BlockListPosition, limit int) ([]domain.BlockedPartner, bool, error) {
	f.listedAfter, f.listedLimit = after, limit
	if err := f.called("ListBlocked"); err != nil {
		return nil, false, err
	}
	var listed []domain.BlockedPartner
	for _, b := range slices.Backward(f.blocks) {
		if b.blocker == blocker {
			listed = append(listed, domain.BlockedPartner{Partner: b.blocked, BlockedAt: b.at})
		}
	}
	return listed, f.listedMore, nil
}

// Directions は、中断された文脈では、失敗する。
func (f *fakeBlocks) Directions(ctx context.Context, viewer domain.UserID, others []domain.UserID) (map[domain.UserID]domain.BlockDirection, error) {
	if err := f.called("Directions"); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	directions := map[domain.UserID]domain.BlockDirection{}
	for _, other := range others {
		direction := domain.BlockDirection{Blocking: f.index(viewer, other) >= 0, BlockedBy: f.index(other, viewer) >= 0}
		if direction.Related() {
			directions[other] = direction
		}
	}
	return directions, nil
}

// fakeCount は、CountOf が返す、数える登録の数と、順を示す値。
type fakeCount struct {
	counted  int
	revision outport.Revision
}

// fakeRegistration は、fakeDelivery の、1つの登録。
type fakeRegistration struct {
	user    domain.UserID
	session domain.SessionID
	// established と、disconnected は、成り立った段階と、切れた段階へ、進んだことを示す。
	established, disconnected bool
}

// fakePresence は、届けられた、プレゼンスの変化と、宛先。
type fakePresence struct {
	to   []domain.UserID
	item outport.DeliveredPresence
}

// fakeDelivery は、出力ポート Delivery の、偽の実装。登録の段階と、数と、順を示す値を持つ。口には、何も渡さない。
type fakeDelivery struct {
	events *[]string

	// counts は、利用者ごとの、CountOf が返す値。ない利用者は、登録から数える。
	counts map[domain.UserID]fakeCount

	registrations map[outport.RegistrationID]fakeRegistration
	revision      outport.Revision

	deliveredTo   []domain.UserID
	deliveredConv domain.Conversation
	deliveredMsg  domain.Message
	// presences は、届けられた、プレゼンスの変化。
	presences []fakePresence

	registeredUser    domain.UserID
	registeredSession domain.SessionID
	registeredSink    outport.DeliverySink
	registeredID      outport.RegistrationID
	removed           []outport.RegistrationID
	// onRegister は、登録の時に呼ぶ。nil でもよい。
	onRegister func()

	terminated []domain.SessionID
}

func (f *fakeDelivery) Register(user domain.UserID, session domain.SessionID, sink outport.DeliverySink) outport.RegistrationID {
	noteEvent(f.events, "Register")
	f.registeredUser, f.registeredSession, f.registeredSink = user, session, sink
	f.registeredID++
	f.change(user, func() { f.registrations[f.registeredID] = fakeRegistration{user: user, session: session} })
	if f.onRegister != nil {
		f.onRegister()
	}
	return f.registeredID
}

// change は、user の登録を、apply で変え、順を示す値を進めて、前後の数とともに返す。
func (f *fakeDelivery) change(user domain.UserID, apply func()) outport.PresenceShift {
	before := f.count(user)
	apply()
	f.revision++
	return outport.PresenceShift{Before: before, After: f.count(user), Revision: f.revision}
}

// count は、user の、数える登録の数を返す。
func (f *fakeDelivery) count(user domain.UserID) int {
	n := 0
	for _, reg := range f.registrations {
		if reg.user == user && reg.established {
			n++
		}
	}
	return n
}

func (f *fakeDelivery) Establish(id outport.RegistrationID) (outport.PresenceShift, bool) {
	noteEvent(f.events, "Establish")
	reg, found := f.registrations[id]
	if !found || reg.established {
		return outport.PresenceShift{}, false
	}
	reg.established = true
	return f.change(reg.user, func() { f.registrations[id] = reg }), true
}

func (f *fakeDelivery) Disconnect(id outport.RegistrationID) (outport.PresenceShift, bool) {
	noteEvent(f.events, "Disconnect")
	reg, found := f.registrations[id]
	if !found || !reg.established || reg.disconnected {
		return outport.PresenceShift{}, false
	}
	reg.disconnected = true
	return f.change(reg.user, func() { f.registrations[id] = reg }), true
}

func (f *fakeDelivery) Remove(id outport.RegistrationID) (outport.PresenceShift, bool) {
	noteEvent(f.events, "Remove")
	f.removed = append(f.removed, id)
	reg, found := f.registrations[id]
	if !found {
		return outport.PresenceShift{}, false
	}
	return f.change(reg.user, func() { delete(f.registrations, id) }), true
}

func (f *fakeDelivery) Terminate(session domain.SessionID) outport.PresenceShift {
	noteEvent(f.events, "Terminate")
	f.terminated = append(f.terminated, session)
	var user domain.UserID
	var ids []outport.RegistrationID
	for id, reg := range f.registrations {
		if reg.session == session {
			user, ids = reg.user, append(ids, id)
		}
	}
	if len(ids) == 0 {
		return outport.PresenceShift{Revision: f.revision}
	}
	return f.change(user, func() {
		for _, id := range ids {
			delete(f.registrations, id)
		}
	})
}

func (f *fakeDelivery) CountOf(user domain.UserID) (int, outport.Revision) {
	noteEvent(f.events, "CountOf")
	if fixed, ok := f.counts[user]; ok {
		return fixed.counted, fixed.revision
	}
	return f.count(user), f.revision
}

func (f *fakeDelivery) Deliver(recipients []domain.UserID, item outport.Delivered) {
	noteEvent(f.events, "Deliver")
	if item.Presence != nil {
		f.presences = append(f.presences, fakePresence{to: recipients, item: *item.Presence})
		return
	}
	f.deliveredTo, f.deliveredConv, f.deliveredMsg = recipients, item.Message.Conversation, item.Message.Message
}

// fixture は、偽の実装の組。alice、bob、carol が、登録し、ログインしている(as)。
// alice と bob の会話と、bob と carol の会話が、成立している。
type fixture struct {
	events   []string
	store    *fakeStore
	blocks   *fakeBlocks
	delivery *fakeDelivery
	accounts *fakeAccounts
	sessions *fakeSessions
	hasher   *fakeHasher
	notifier *fakeNotifier
	limiter  *fakeLimiter
	log      *fakeLog
	random   *fakeRandom
	detached *Detached
	nowCalls int
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		// ミリ秒より細かい値と、協定世界時でない基準を持つ時刻。
		now: time.Date(2026, 12, 27, 21, 30, 45, 123456789, time.FixedZone("JST", 9*60*60)),
	}
	f.store = &fakeStore{
		events: &f.events,
		convs: []domain.Conversation{
			{ID: domain.RestoreConversationID(convAliceBob), Pair: mustPair(t, alice, bob)},
			{ID: domain.RestoreConversationID(convBobCarol), Pair: mustPair(t, bob, carol)},
		},
		saveCreated:        true,
		historyAnchorFound: true,
	}
	f.blocks = &fakeBlocks{events: &f.events, errs: map[string]error{}}
	f.delivery = &fakeDelivery{events: &f.events, registrations: map[outport.RegistrationID]fakeRegistration{}}
	f.accounts = &fakeAccounts{events: &f.events, errs: map[string]error{}, applications: map[domain.TokenHash]domain.Application{}}
	f.sessions = &fakeSessions{events: &f.events, errs: map[string]error{}, sessions: map[domain.TokenHash]domain.Session{}}
	f.accounts.resets, f.accounts.sessions = map[domain.TokenHash]domain.ResetApplication{}, f.sessions
	f.accounts.changes = map[domain.TokenHash]domain.ContactChange{}
	for _, user := range []domain.UserID{alice, bob, carol} {
		f.addUser(t, handleOf(user)+"@example.com", user, validSecret)
		f.sessions.sessions[tokenOf(user).Hash()] = domain.Session{ID: sessionOf(user), User: user, ExpiresAt: f.now.Add(time.Hour)}
	}
	f.hasher = &fakeHasher{}
	f.notifier = &fakeNotifier{events: &f.events}
	f.limiter = &fakeLimiter{requests: map[string][]time.Time{}, attempts: map[string][]time.Time{}}
	f.log = &fakeLog{}
	f.random = &fakeRandom{}
	f.detached = &Detached{}
	return f
}

func (f *fixture) clock() time.Time {
	f.nowCalls++
	return f.now
}

func mustPair(t *testing.T, a, b domain.UserID) domain.Pair {
	t.Helper()
	pair, err := domain.NewPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// handleOf は、利用者の識別名を返す。
func handleOf(user domain.UserID) string { return strings.TrimPrefix(string(user), "id-") }

// tokenOf は、fixture が、利用者に与えた、ログイン状態を示す資格を返す。
func tokenOf(user domain.UserID) domain.Token {
	seed := map[domain.UserID]byte{alice: 101, bob: 102, carol: 103}[user]
	token, err := domain.NewToken(&fakeRandom{next: seed})
	if err != nil {
		panic(err)
	}
	return token
}

// sessionOf は、fixture が、利用者に与えた、ログイン状態の識別子を返す。
func sessionOf(user domain.UserID) domain.SessionID {
	return domain.RestoreSessionID("session-" + handleOf(user))
}

// as は、利用者の要求に伴うものを返す。
func as(user domain.UserID) inport.Caller {
	return inport.Caller{Token: tokenOf(user).Reveal(), Source: testSource}
}

func ptr(s string) *string { return &s }

// wantRejection は、err が、reason の拒否であることを確かめる。
func wantRejection(t *testing.T, err error, reason inport.Reason) {
	t.Helper()
	var rejection inport.Rejection
	if !errors.As(err, &rejection) {
		t.Fatalf("拒否ではない: %v", err)
	}
	if rejection.Reason != reason {
		t.Fatalf("拒否の理由が違う: got %d, want %d", rejection.Reason, reason)
	}
	// ドメインのエラーの値を、そのまま返さない。
	for _, domainErr := range []error{
		domain.ErrSelfPair, domain.ErrConversationIDInvalid, domain.ErrSendIDInvalid, domain.ErrPositionInvalid, domain.ErrListPositionInvalid,
		domain.ErrBlockListPositionInvalid, domain.ErrUserIDInvalid,
		domain.ErrBodyInvalidChar, domain.ErrBodyTooLong, domain.ErrBodyEmpty,
		domain.ErrTokenInvalid, domain.ErrContactInvalid, domain.ErrHandleTooShort, domain.ErrHandleTooLong, domain.ErrHandleInvalidChar,
		domain.ErrSecretTooShort, domain.ErrSecretTooLong,
	} {
		if errors.Is(err, domainErr) {
			t.Fatalf("ドメインのエラーの値を、返している: %v", domainErr)
		}
	}
}

// wantFailure は、err が、拒否ではなく、注入した失敗による、処理の失敗(CMN-07)であることを確かめる。
func wantFailure(t *testing.T, err error) {
	t.Helper()
	wantFailureOf(t, err, errInjected)
}

// wantFailureOf は、err が、拒否ではなく、cause による、処理の失敗(CMN-07)であることを確かめる。
func wantFailureOf(t *testing.T, err, cause error) {
	t.Helper()
	if err == nil {
		t.Fatalf("失敗が、返らなかった")
	}
	var rejection inport.Rejection
	if errors.As(err, &rejection) {
		t.Fatalf("失敗が、拒否として返った: 理由 %d", rejection.Reason)
	}
	if !errors.Is(err, cause) {
		t.Fatalf("元のエラーを、辿れない: %v", err)
	}
}

// wantEvents は、出力ポートが呼ばれた順を確かめる。
func wantEvents(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("出力ポートの呼び出しが違う: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("出力ポートの呼び出しが違う: got %v, want %v", got, want)
		}
	}
}
