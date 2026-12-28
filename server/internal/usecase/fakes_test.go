package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/inport"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// テストで使う、利用者と、会話。
const (
	alice domain.UserID = "alice"
	bob   domain.UserID = "bob"
	carol domain.UserID = "carol"

	convAliceBob = "11111111-1111-4111-8111-111111111111"
	convBobCarol = "22222222-2222-4222-8222-222222222222"
	convUnknown  = "99999999-9999-4999-8999-999999999999"
	sendID1      = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

var errInjected = errors.New("注入した失敗")

// fakeUsers は、出力ポート Users の、偽の実装。
type fakeUsers map[domain.UserID]bool

func (f fakeUsers) Exists(id domain.UserID) bool { return f[id] }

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
}

func (f *fakeStore) FindByPair(_ context.Context, pair domain.Pair) (domain.Conversation, bool, error) {
	*f.events = append(*f.events, "FindByPair")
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
	*f.events = append(*f.events, "Find")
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
	*f.events = append(*f.events, "Save")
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
	*f.events = append(*f.events, "History")
	f.historyID, f.historyBefore, f.historyLimit = id, before, limit
	return f.historyMsgs, f.historyMore, f.historyAnchorFound, f.historyErr
}

// fakeDelivery は、出力ポート Delivery の、偽の実装。
type fakeDelivery struct {
	events *[]string

	deliveredTo  []domain.UserID
	deliveredMsg domain.Message

	registeredUser  domain.UserID
	registeredSink  outport.MessageSink
	unregisterCalls int
}

func (f *fakeDelivery) Register(user domain.UserID, sink outport.MessageSink) func() {
	*f.events = append(*f.events, "Register")
	f.registeredUser, f.registeredSink = user, sink
	return func() { f.unregisterCalls++ }
}

func (f *fakeDelivery) Deliver(recipients []domain.UserID, msg domain.Message) {
	*f.events = append(*f.events, "Deliver")
	f.deliveredTo, f.deliveredMsg = recipients, msg
}

// fixture は、偽の実装の組。alice と bob の会話と、bob と carol の会話が、成立している。
type fixture struct {
	events   []string
	users    fakeUsers
	store    *fakeStore
	delivery *fakeDelivery
	accounts *fakeAccounts
	hasher   *fakeHasher
	notifier *fakeNotifier
	limiter  *fakeLimiter
	log      *fakeLog
	random   *fakeRandom
	nowCalls int
	now      time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		users: fakeUsers{alice: true, bob: true, carol: true},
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
	f.delivery = &fakeDelivery{events: &f.events}
	f.accounts = &fakeAccounts{events: &f.events, errs: map[string]error{}, applications: map[domain.TokenHash]domain.Application{}}
	f.hasher = &fakeHasher{}
	f.notifier = &fakeNotifier{events: &f.events}
	f.limiter = &fakeLimiter{requests: map[string][]time.Time{}, attempts: map[string][]time.Time{}}
	f.log = &fakeLog{}
	f.random = &fakeRandom{}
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
		domain.ErrSelfPair, domain.ErrConversationIDInvalid, domain.ErrSendIDInvalid, domain.ErrPositionInvalid,
		domain.ErrBodyInvalidChar, domain.ErrBodyTooLong, domain.ErrBodyEmpty,
	} {
		if errors.Is(err, domainErr) {
			t.Fatalf("ドメインのエラーの値を、返している: %v", domainErr)
		}
	}
}

// wantFailure は、err が、拒否ではなく、処理の失敗(CMN-07)であることを確かめる。
func wantFailure(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatalf("失敗が、返らなかった")
	}
	var rejection inport.Rejection
	if errors.As(err, &rejection) {
		t.Fatalf("失敗が、拒否として返った: 理由 %d", rejection.Reason)
	}
	if !errors.Is(err, errInjected) {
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
