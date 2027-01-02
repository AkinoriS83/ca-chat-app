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

	// resets は、再設定の申し込み。Contact は、引く時に、利用者から入れる。
	resets map[domain.TokenHash]domain.ResetApplication
	// sessions は、秘密を置き換える操作が、ログイン状態を除く先。
	sessions *fakeSessions
	// stale は、秘密を置き換える操作が、置き換えずに、SecretStale を返す、残りの回数。onStale は、その度に呼ぶ。nil でもよい。
	stale   int
	onStale func()
	// replaceResult は、秘密を置き換える操作の結果。nil の場合は、置き換える。
	replaceResult *outport.SecretReplacement
	// replacing は、秘密を置き換える操作に渡された、判定に使った値。
	replacing []domain.StoredSecret

	// result は、CompleteRegistration の結果。ゼロ値の場合は、利用者を作る。
	result *outport.RegistrationResult

	// resetUnsaved は、SaveResetApplication が、連絡先が変わっていたとして、保管しないこと。
	resetUnsaved bool

	// changes は、連絡先の変更の申し込み。
	changes map[domain.TokenHash]domain.ContactChange
	// updateResult と contactResult は、UpdateProfile と、ReplaceContact の結果。nil の場合は、置き換える。
	updateResult  *outport.ProfileUpdateResult
	contactResult *outport.ContactReplaceResult

	deletedAt []time.Time
}

func (f *fakeAccounts) called(name string) error {
	noteEvent(f.events, name)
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

func (f *fakeAccounts) FindByIDs(_ context.Context, ids []domain.UserID) (map[domain.UserID]domain.User, error) {
	if err := f.called("FindByIDs"); err != nil {
		return nil, err
	}
	users := map[domain.UserID]domain.User{}
	for _, a := range f.users {
		if slices.Contains(ids, a.user.ID) {
			users[a.user.ID] = a.user
		}
	}
	return users, nil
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

func (f *fakeAccounts) FindSecretByID(_ context.Context, id domain.UserID) (domain.StoredSecret, bool, error) {
	if err := f.called("FindSecretByID"); err != nil {
		return domain.StoredSecret{}, false, err
	}
	if a := f.find(id); a != nil {
		return a.secret, true, nil
	}
	return domain.StoredSecret{}, false, nil
}

func (f *fakeAccounts) find(id domain.UserID) *account {
	for i := range f.users {
		if f.users[i].user.ID == id {
			return &f.users[i]
		}
	}
	return nil
}

func (f *fakeAccounts) SaveResetApplication(_ context.Context, user domain.UserID, contact domain.Contact, token domain.TokenHash, expiresAt time.Time) (bool, error) {
	if err := f.called("SaveResetApplication"); err != nil {
		return false, err
	}
	if f.resetUnsaved || f.find(user).contact != contact.String() {
		return false, nil
	}
	for hash, reset := range f.resets {
		if reset.User == user {
			delete(f.resets, hash)
		}
	}
	f.resets[token] = domain.ResetApplication{User: user, ExpiresAt: expiresAt}
	return true, nil
}

func (f *fakeAccounts) UpdateProfile(_ context.Context, user domain.UserID, handle *domain.Handle, name *domain.DisplayName) (domain.User, outport.ProfileUpdateResult, error) {
	if err := f.called("UpdateProfile"); err != nil {
		return domain.User{}, 0, err
	}
	if f.updateResult != nil {
		return domain.User{}, *f.updateResult, nil
	}
	a := f.find(user)
	if handle != nil {
		a.user.Handle = *handle
	}
	if name != nil {
		a.user.DisplayName = *name
	}
	return a.user, outport.ProfileUpdated, nil
}

func (f *fakeAccounts) SaveContactChange(_ context.Context, user domain.UserID, newContact domain.Contact, token domain.TokenHash, expiresAt time.Time) error {
	if err := f.called("SaveContactChange"); err != nil {
		return err
	}
	f.removeChange(user)
	f.changes[token] = domain.ContactChange{User: user, NewContact: newContact, ExpiresAt: expiresAt}
	return nil
}

func (f *fakeAccounts) DeleteContactChange(_ context.Context, user domain.UserID) error {
	if err := f.called("DeleteContactChange"); err != nil {
		return err
	}
	f.removeChange(user)
	return nil
}

func (f *fakeAccounts) removeChange(user domain.UserID) {
	for hash, change := range f.changes {
		if change.User == user {
			delete(f.changes, hash)
		}
	}
}

func (f *fakeAccounts) FindContactChange(_ context.Context, user domain.UserID, token domain.TokenHash) (domain.ContactChange, bool, error) {
	if err := f.called("FindContactChange"); err != nil {
		return domain.ContactChange{}, false, err
	}
	change, found := f.changes[token]
	if !found || change.User != user {
		return domain.ContactChange{}, false, nil
	}
	return change, true, nil
}

func (f *fakeAccounts) ReplaceContact(_ context.Context, user domain.UserID, token domain.TokenHash) (outport.ContactReplaceResult, error) {
	if err := f.called("ReplaceContact"); err != nil {
		return 0, err
	}
	if f.contactResult != nil {
		return *f.contactResult, nil
	}
	f.find(user).contact = f.changes[token].NewContact.String()
	delete(f.changes, token)
	for hash, reset := range f.resets {
		if reset.User == user {
			delete(f.resets, hash)
		}
	}
	return outport.ContactReplaced, nil
}

func (f *fakeAccounts) DeleteExpiredContactChanges(_ context.Context, now time.Time) error {
	f.deletedAt = append(f.deletedAt, now)
	return f.called("DeleteExpiredContactChanges")
}

func (f *fakeAccounts) FindResetApplication(_ context.Context, token domain.TokenHash) (domain.ResetApplication, domain.StoredSecret, bool, error) {
	if err := f.called("FindResetApplication"); err != nil {
		return domain.ResetApplication{}, domain.StoredSecret{}, false, err
	}
	reset, found := f.resets[token]
	if !found {
		return domain.ResetApplication{}, domain.StoredSecret{}, false, nil
	}
	a := f.find(reset.User)
	reset.Contact = domain.RestoreContact(a.contact)
	return reset, a.secret, true, nil
}

func (f *fakeAccounts) CompleteReset(_ context.Context, token domain.TokenHash, expected, replacement domain.StoredSecret) (outport.SecretReplacement, error) {
	return f.replaceSecret("CompleteReset", expected, func() outport.SecretReplacement {
		reset, found := f.resets[token]
		if !found {
			return outport.SecretReplacement{Result: outport.SecretTargetGone}
		}
		a := f.find(reset.User)
		if a.secret != expected {
			return outport.SecretReplacement{Result: outport.SecretStale}
		}
		a.secret = replacement
		delete(f.resets, token)
		return outport.SecretReplacement{Result: outport.SecretReplaced, Removed: f.sessions.removeOf(reset.User, nil)}
	})
}

func (f *fakeAccounts) ChangeSecret(_ context.Context, user domain.UserID, keep domain.SessionID, expected, replacement domain.StoredSecret) (outport.SecretReplacement, error) {
	return f.replaceSecret("ChangeSecret", expected, func() outport.SecretReplacement {
		a := f.find(user)
		if a.secret != expected {
			return outport.SecretReplacement{Result: outport.SecretStale}
		}
		a.secret = replacement
		return outport.SecretReplacement{Result: outport.SecretReplaced, Removed: f.sessions.removeOf(user, &keep)}
	})
}

// replaceSecret は、秘密を置き換える操作に、共通の部分。返す結果が指定されていれば、置き換えずに、それを返す。
func (f *fakeAccounts) replaceSecret(name string, expected domain.StoredSecret, replace func() outport.SecretReplacement) (outport.SecretReplacement, error) {
	if err := f.called(name); err != nil {
		return outport.SecretReplacement{}, err
	}
	f.replacing = append(f.replacing, expected)
	if f.stale > 0 {
		f.stale--
		if f.onStale != nil {
			f.onStale()
		}
		return outport.SecretReplacement{Result: outport.SecretStale}, nil
	}
	if f.replaceResult != nil {
		return *f.replaceResult, nil
	}
	return replace(), nil
}

func (f *fakeAccounts) DeleteExpiredResetApplications(_ context.Context, now time.Time) error {
	f.deletedAt = append(f.deletedAt, now)
	return f.called("DeleteExpiredResetApplications")
}

// fakeSessions は、出力ポート Sessions の、偽の実装。
type fakeSessions struct {
	events *[]string
	errs   map[string]error

	mu        sync.Mutex
	sessions  map[domain.TokenHash]domain.Session
	created   int
	deletedAt []time.Time

	// stale は、ReplaceSession が、秘密が変わっていたとして、作らないこと。
	stale bool
	// expected は、ReplaceSession に渡された、照合に使った秘密。
	expected []domain.StoredSecret
}

func (f *fakeSessions) called(name string) error {
	noteEvent(f.events, name)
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

// removeOf は、keep を除く、利用者のログイン状態を除き、その識別子を返す。
func (f *fakeSessions) removeOf(user domain.UserID, keep *domain.SessionID) []domain.SessionID {
	f.mu.Lock()
	defer f.mu.Unlock()
	var removed []domain.SessionID
	for hash, session := range f.sessions {
		if session.User == user && (keep == nil || session.ID != *keep) {
			delete(f.sessions, hash)
			removed = append(removed, session.ID)
		}
	}
	return removed
}

func (f *fakeSessions) ReplaceSession(_ context.Context, old *domain.SessionID, token domain.TokenHash, user domain.UserID, expected domain.StoredSecret, expiresAt time.Time) (domain.Session, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.called("ReplaceSession"); err != nil {
		return domain.Session{}, false, err
	}
	f.expected = append(f.expected, expected)
	if f.stale {
		return domain.Session{}, false, nil
	}
	if old != nil {
		f.remove(*old)
	}
	f.created++
	session := domain.Session{ID: domain.RestoreSessionID("new-" + strconv.Itoa(f.created)), User: user, ExpiresAt: expiresAt}
	f.sessions[token] = session
	return session, true, nil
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
	err      error // どちらの計算も、失敗させる
	hashErr  error // Hash だけを、失敗させる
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
	if err := errors.Join(f.err, f.hashErr); err != nil {
		return domain.StoredSecret{}, err
	}
	return fakeHash(secret.Reveal()), nil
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
	// hold は、切り離した処理での送信を、閉じるまで、待たせる。nil の場合は、待たせない。
	hold chan struct{}
}

func (f *fakeNotifier) SendConfirmation(_ context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	noteEvent(f.events, "SendConfirmation")
	f.sent = append(f.sent, notice{kind: "確認", to: to.String(), lang: lang, link: link, sentAt: sentAt, expiresAt: expiresAt})
	return f.err
}

func (f *fakeNotifier) SendAlreadyRegistered(_ context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error {
	noteEvent(f.events, "SendAlreadyRegistered")
	f.sent = append(f.sent, notice{kind: "登録済み", to: to.String(), lang: lang, sentAt: sentAt})
	return f.err
}

func (f *fakeNotifier) SendReset(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return f.detached(ctx, "SendReset", notice{kind: "再設定", to: to.String(), lang: lang, link: link, sentAt: sentAt, expiresAt: expiresAt})
}

func (f *fakeNotifier) SendResetCompleted(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language) error {
	return f.detached(ctx, "SendResetCompleted", notice{kind: "再設定の完了", to: to.String(), lang: lang, sentAt: sentAt})
}

func (f *fakeNotifier) SendContactChange(ctx context.Context, sentAt time.Time, to domain.Contact, lang domain.Language, link string, expiresAt time.Time) error {
	return f.detached(ctx, "SendContactChange", notice{kind: "連絡先の変更", to: to.String(), lang: lang, link: link, sentAt: sentAt, expiresAt: expiresAt})
}

// detached は、切り離した処理から呼ばれる送信。文脈が終わっていれば、成果物と同じく、送らずに、失敗する。
func (f *fakeNotifier) detached(ctx context.Context, name string, n notice) error {
	if f.hold != nil {
		<-f.hold
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	noteEvent(f.events, name)
	f.sent = append(f.sent, n)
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
// 元のエラーは、want の Err である。Err がない場合は、注入した失敗である。
func wantRecorded(t *testing.T, log *fakeLog, want ...outport.Event) {
	t.Helper()
	if len(log.recorded) != len(want) {
		t.Fatalf("記録の数が違う: got %+v, want %+v", log.recorded, want)
	}
	for i, event := range log.recorded {
		cause := want[i].Err
		if cause == nil {
			cause = errInjected
		}
		if failed := event.Kind == outport.EventFailure; failed != (event.Err != nil) || failed && !errors.Is(event.Err, cause) {
			t.Errorf("%d 件目のエラーが違う: %v", i, event.Err)
		}
		event.Err = want[i].Err
		if !event.At.Equal(want[i].At) {
			t.Errorf("%d 件目の時刻が違う: got %v, want %v", i, event.At, want[i].At)
		}
		event.At = want[i].At
		if event != want[i] {
			t.Errorf("%d 件目が違う: got %+v, want %+v", i, event, want[i])
		}
	}
}
