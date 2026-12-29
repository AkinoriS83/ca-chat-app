package usecase

import (
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

const testSource = "192.0.2.1"

// account は、偽の実装が保管する利用者。
type account struct {
	contact string
	user    domain.User
	secret  domain.StoredSecret
}

// fakeAccounts は、出力ポート Accounts の、偽の実装。呼ばれた操作を覚える。errs は、操作の名前ごとの、注入する失敗である。
type fakeAccounts struct {
	events *[]string
	errs   map[string]error

	users        []account
	applications map[domain.TokenHash]domain.Application

	// result は、CompleteRegistration の結果。ゼロ値の場合は、利用者を作る。
	result *outport.RegistrationResult

	deletedAt []time.Time
}

func (f *fakeAccounts) called(name string) error {
	*f.events = append(*f.events, name)
	return f.errs[name]
}

func (f *fakeAccounts) FindByContact(_ context.Context, contact domain.Contact) (domain.User, domain.StoredSecret, bool, error) {
	if err := f.called("FindByContact"); err != nil {
		return domain.User{}, domain.StoredSecret{}, false, err
	}
	for _, a := range f.users {
		if a.contact == contact.String() {
			return a.user, a.secret, true, nil
		}
	}
	return domain.User{}, domain.StoredSecret{}, false, nil
}

func (f *fakeAccounts) FindByHandle(_ context.Context, handle domain.Handle) (domain.User, bool, error) {
	if err := f.called("FindByHandle"); err != nil {
		return domain.User{}, false, err
	}
	for _, a := range f.users {
		if a.user.Handle == handle {
			return a.user, true, nil
		}
	}
	return domain.User{}, false, nil
}

func (f *fakeAccounts) FindByID(_ context.Context, id domain.UserID) (domain.User, bool, error) {
	if err := f.called("FindByID"); err != nil {
		return domain.User{}, false, err
	}
	for _, a := range f.users {
		if a.user.ID == id {
			return a.user, true, nil
		}
	}
	return domain.User{}, false, nil
}

func (f *fakeAccounts) SaveApplication(_ context.Context, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) error {
	if err := f.called("SaveApplication"); err != nil {
		return err
	}
	for hash, app := range f.applications {
		if app.Contact == contact {
			delete(f.applications, hash)
		}
	}
	f.applications[token] = domain.Application{Contact: contact, ExpiresAt: expiresAt}
	return nil
}

func (f *fakeAccounts) FindApplication(_ context.Context, token domain.TokenHash) (domain.Application, bool, error) {
	if err := f.called("FindApplication"); err != nil {
		return domain.Application{}, false, err
	}
	app, found := f.applications[token]
	return app, found, nil
}

func (f *fakeAccounts) CompleteRegistration(_ context.Context, token domain.TokenHash, handle domain.Handle, name domain.DisplayName, secret domain.StoredSecret) (outport.RegistrationResult, error) {
	if err := f.called("CompleteRegistration"); err != nil {
		return 0, err
	}
	if f.result != nil {
		return *f.result, nil
	}
	f.users = append(f.users, account{
		contact: f.applications[token].Contact.String(),
		user:    domain.User{ID: domain.UserID("id-" + handle.String()), Handle: handle, DisplayName: name},
		secret:  secret,
	})
	delete(f.applications, token)
	return outport.RegistrationCompleted, nil
}

func (f *fakeAccounts) DeleteExpiredApplications(_ context.Context, now time.Time) error {
	f.deletedAt = append(f.deletedAt, now)
	return f.called("DeleteExpiredApplications")
}

// fakeSessions は、出力ポート Sessions の、偽の実装。
type fakeSessions struct {
	events *[]string
	errs   map[string]error

	mu        sync.Mutex
	sessions  map[domain.TokenHash]domain.Session
	created   int
	deletedAt []time.Time
}

func (f *fakeSessions) called(name string) error {
	*f.events = append(*f.events, name)
	return f.errs[name]
}

func (f *fakeSessions) FindSession(_ context.Context, token domain.TokenHash) (domain.Session, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("FindSession"); err != nil {
		return domain.Session{}, false, err
	}
	session, found := f.sessions[token]
	return session, found, nil
}

func (f *fakeSessions) remove(id domain.SessionID) {
	for hash, session := range f.sessions {
		if session.ID == id {
			delete(f.sessions, hash)
		}
	}
}

func (f *fakeSessions) ReplaceSession(_ context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expiresAt time.Time) (domain.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("ReplaceSession"); err != nil {
		return domain.Session{}, err
	}
	if old != nil {
		f.remove(*old)
	}
	f.created++
	session := domain.Session{ID: domain.RestoreSessionID("new-" + strconv.Itoa(f.created)), User: user, ExpiresAt: expiresAt}
	f.sessions[token] = session
	return session, nil
}

func (f *fakeSessions) DeleteSession(_ context.Context, id domain.SessionID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("DeleteSession"); err != nil {
		return err
	}
	f.remove(id)
	return nil
}

func (f *fakeSessions) DeleteExpiredSessions(_ context.Context, now time.Time) error {
	f.deletedAt = append(f.deletedAt, now)
	return f.called("DeleteExpiredSessions")
}

// fakeHasher は、出力ポート SecretHasher の、偽の実装。
type fakeHasher struct {
	mu       sync.Mutex
	err      error
	hashed   int
	verified []domain.StoredSecret // Verify に渡された、保管した値
}

func fakeHash(secret string) domain.StoredSecret {
	return domain.RestoreStoredSecret("計算した値:" + secret)
}

func (f *fakeHasher) Hash(_ context.Context, secret domain.Secret) (domain.StoredSecret, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hashed++
	return fakeHash(secret.Reveal()), f.err
}

func (f *fakeHasher) Verify(_ context.Context, stored domain.StoredSecret, secret string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verified = append(f.verified, stored)
	return f.err == nil && stored == fakeHash(secret), f.err
}

// notice は、送られた案内。
type notice struct {
	kind, to, link    string
	lang              domain.Language
	sentAt, expiresAt time.Time
}

// fakeNotifier は、出力ポート Notifier の、偽の実装。
type fakeNotifier struct {
	events *[]string
	err    error
	sent   []notice
}

func (f *fakeNotifier) SendConfirmation(_ context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	*f.events = append(*f.events, "SendConfirmation")
	f.sent = append(f.sent, notice{kind: "確認", to: to.String(), lang: lang, link: link, sentAt: sentAt, expiresAt: expiresAt})
	return f.err
}

func (f *fakeNotifier) SendAlreadyRegistered(_ context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error {
	*f.events = append(*f.events, "SendAlreadyRegistered")
	f.sent = append(f.sent, notice{kind: "登録済み", to: to.String(), lang: lang, sentAt: sentAt})
	return f.err
}

// fakeLimiter は、出力ポート Limiter の、偽の実装。渡された単位を覚え、約束の通りに数える。
type fakeLimiter struct {
	mu       sync.Mutex
	limits   []outport.Limit
	requests map[string][]time.Time
	attempts map[string][]time.Time
	cleared  []string
	purgedAt []time.Time
}

func (f *fakeLimiter) Allow(now time.Time, limits ...outport.Limit) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limits = append(f.limits, limits...)
	for _, limit := range limits {
		f.requests[limit.Key] = slices.DeleteFunc(f.requests[limit.Key], func(at time.Time) bool { return now.Sub(at) >= limit.Window })
		if len(f.requests[limit.Key]) >= limit.Max {
			return false
		}
	}
	for _, limit := range limits {
		f.requests[limit.Key] = append(f.requests[limit.Key], now)
	}
	return true
}

func (f *fakeLimiter) CountAttempt(now time.Time, limit outport.Limit) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.limits = append(f.limits, limit)
	counted := f.attempts[limit.Key]
	if len(counted) > 0 && now.Sub(counted[len(counted)-1]) >= limit.Window {
		counted = nil
	}
	if len(counted) >= limit.Max {
		return false
	}
	f.attempts[limit.Key] = append(counted, now)
	return true
}

func (f *fakeLimiter) Clear(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cleared = append(f.cleared, key)
	delete(f.attempts, key)
}

func (f *fakeLimiter) Purge(now time.Time) { f.purgedAt = append(f.purgedAt, now) }

// fakeLog は、出力ポート EventLog の、偽の実装。
type fakeLog struct {
	mu       sync.Mutex
	recorded []outport.Event
}

func (f *fakeLog) Record(event outport.Event) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, event)
}

// fakeRandom は、乱数の代わりに、読むたびに、異なる値を返す。
type fakeRandom struct {
	next byte
	err  error
}

func (f *fakeRandom) Read(p []byte) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.next++
	for i := range p {
		p[i] = f.next
	}
	return len(p), nil
}

var _ io.Reader = (*fakeRandom)(nil)

// newToken は、テストで使う資格を作る。seed が同じであれば、同じ値になる。
func newToken(t *testing.T, seed byte) domain.Token {
	t.Helper()
	token, err := domain.NewToken(&fakeRandom{next: seed - 1})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func mustContact(t *testing.T, raw string) domain.Contact {
	t.Helper()
	contact, err := domain.NewContact(raw)
	if err != nil {
		t.Fatal(err)
	}
	return contact
}

// wantRecorded は、記録された出来事を、確かめる(CMN-12)。失敗の出来事は、元のエラーを、辿れることを確かめる。
func wantRecorded(t *testing.T, log *fakeLog, want ...outport.Event) {
	t.Helper()
	if len(log.recorded) != len(want) {
		t.Fatalf("記録の数が違う: got %+v, want %+v", log.recorded, want)
	}
	for i, event := range log.recorded {
		if failed := event.Kind == outport.EventFailure; failed != (event.Err != nil) || failed && !errors.Is(event.Err, errInjected) {
			t.Errorf("%d 件目のエラーが違う: %v", i, event.Err)
		}
		event.Err = nil
		if !event.At.Equal(want[i].At) {
			t.Errorf("%d 件目の時刻が違う: got %v, want %v", i, event.At, want[i].At)
		}
		event.At = want[i].At
		if event != want[i] {
			t.Errorf("%d 件目が違う: got %+v, want %+v", i, event, want[i])
		}
	}
}
