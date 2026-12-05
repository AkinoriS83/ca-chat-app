package usecase

import (
	"context"
	"maps"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 秘密と連絡先のユースケースが使う、テスト用のポートの実装である(ADR-044、ADR-045)。
// 直列にすることと、条件は、再現しない(ADR-044 の Consequences)。前提が成り立たなかった場合の分岐は、
// テストが、状態を変えて作る(beforeAccountTx)。

// FindAccount は、識別子が一致する利用者の、利用者、連絡先、保管した秘密を返す。
func (f *fakeUsers) FindAccount(_ context.Context, id domain.UserID) (domain.Account, bool, error) {
	f.accountLookups++
	if f.err != nil {
		return domain.Account{}, false, f.err
	}
	for contact, account := range f.accounts {
		if account.user.ID == id {
			return domain.Account{User: account.user, Contact: domain.RestoreContact(contact), Secret: account.secret}, true, nil
		}
	}
	return domain.Account{}, false, nil
}

// contactOf は、利用者の、現在の連絡先を返す。
func (f *fakeUsers) contactOf(id domain.UserID) string {
	for contact, account := range f.accounts {
		if account.user.ID == id {
			return contact
		}
	}
	return ""
}

// fakeSecretResets は、port.SecretResetStore の、テスト用の実装である。
type fakeSecretResets struct {
	log   *callLog
	users *fakeUsers

	byUser    map[domain.UserID]fakeSignup
	placeErr  error
	findErr   error
	deleteErr error
	placed    int // PlaceForContact が呼ばれた回数
	deletedAt []time.Time
}

func newFakeSecretResets(users *fakeUsers) *fakeSecretResets {
	return &fakeSecretResets{users: users, byUser: map[domain.UserID]fakeSignup{}}
}

func (f *fakeSecretResets) PlaceForContact(_ context.Context, contact domain.Contact, credential string, expiresAt time.Time) (domain.UserID, bool, error) {
	f.log.add("resets.PlaceForContact")
	f.placed++
	if f.placeErr != nil {
		return "", false, f.placeErr
	}
	account, found := f.users.accounts[contact.String()]
	if !found {
		return "", false, nil
	}
	f.byUser[account.user.ID] = fakeSignup{credential: credential, expiresAt: expiresAt}
	return account.user.ID, true, nil
}

func (f *fakeSecretResets) Find(_ context.Context, credential string, now time.Time) (domain.SecretReset, bool, error) {
	if f.findErr != nil {
		return domain.SecretReset{}, false, f.findErr
	}
	for user, r := range f.byUser {
		if r.credential == credential && now.Before(r.expiresAt) {
			return domain.SecretReset{UserID: user, ExpiresAt: r.expiresAt}, true, nil
		}
	}
	return domain.SecretReset{}, false, nil
}

func (f *fakeSecretResets) DeleteExpired(_ context.Context, now time.Time) error {
	f.log.add("resets.DeleteExpired")
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedAt = append(f.deletedAt, now)
	return nil
}

// fakeContactChanges は、port.ContactChangeStore の、テスト用の実装である。
type fakeContactChanges struct {
	log *callLog

	byUser     map[domain.UserID]fakeContactChange
	putErr     error
	discardErr error
	deleteErr  error
	discarded  []domain.UserID
	deletedAt  []time.Time
}

type fakeContactChange struct {
	newContact string
	credential string
	expiresAt  time.Time
}

func newFakeContactChanges() *fakeContactChanges {
	return &fakeContactChanges{byUser: map[domain.UserID]fakeContactChange{}}
}

func (f *fakeContactChanges) Put(_ context.Context, user domain.UserID, newContact domain.Contact, credential string, expiresAt time.Time) error {
	f.log.add("changes.Put")
	if f.putErr != nil {
		return f.putErr
	}
	f.byUser[user] = fakeContactChange{newContact: newContact.String(), credential: credential, expiresAt: expiresAt}
	return nil
}

func (f *fakeContactChanges) Discard(_ context.Context, user domain.UserID) error {
	f.log.add("changes.Discard")
	if f.discardErr != nil {
		return f.discardErr
	}
	f.discarded = append(f.discarded, user)
	delete(f.byUser, user)
	return nil
}

func (f *fakeContactChanges) DeleteExpired(_ context.Context, now time.Time) error {
	f.log.add("changes.DeleteExpired")
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedAt = append(f.deletedAt, now)
	return nil
}

// InAccountTransaction は、置き換えのトランザクションを、メモリの上で行う。
// fn がエラーを返した場合は、利用者、ログイン状態、2種類の申し込みを、始める前の状態に戻す(取り消し)。
func (f *fakeStore) InAccountTransaction(ctx context.Context, fn func(ctx context.Context, w port.AccountWriter) error) error {
	if f.beforeAccountTx != nil {
		f.beforeAccountTx()
	}
	accountsBefore := maps.Clone(f.accounts.accounts)
	sessionsBefore := maps.Clone(f.sessions.byCredential)
	resetsBefore := maps.Clone(f.resets.byUser)
	changesBefore := maps.Clone(f.changes.byUser)

	f.inTx = true
	err := fn(ctx, f)
	f.inTx = false
	if err == nil {
		err = f.commitErr
	}
	if err != nil {
		f.accounts.accounts = accountsBefore
		f.sessions.byCredential = sessionsBefore
		f.resets.byUser = resetsBefore
		f.changes.byUser = changesBefore
	}
	return err
}

func (f *fakeStore) SerializeReplacements(_ context.Context, _ domain.UserID) error {
	f.calls = append(f.calls, "SerializeReplacements")
	return f.accountErrs["SerializeReplacements"]
}

func (f *fakeStore) ConfirmSession(_ context.Context, session domain.SessionID, now time.Time) (bool, error) {
	f.calls = append(f.calls, "ConfirmSession")
	if err := f.accountErrs["ConfirmSession"]; err != nil {
		return false, err
	}
	for _, s := range f.sessions.byCredential {
		if s.ID == session && s.ValidAt(now) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) ConfirmSecret(_ context.Context, user domain.UserID, verified domain.SecretHash) (bool, error) {
	f.calls = append(f.calls, "ConfirmSecret")
	if err := f.accountErrs["ConfirmSecret"]; err != nil {
		return false, err
	}
	return f.accounts.accounts[f.accounts.contactOf(user)].secret == verified, nil
}

func (f *fakeStore) ReplaceSecret(_ context.Context, user domain.UserID, secret domain.SecretHash) error {
	f.calls = append(f.calls, "ReplaceSecret")
	if err := f.accountErrs["ReplaceSecret"]; err != nil {
		return err
	}
	contact := f.accounts.contactOf(user)
	account := f.accounts.accounts[contact]
	account.secret = secret
	f.accounts.accounts[contact] = account
	return nil
}

func (f *fakeStore) RevokeSessions(_ context.Context, user domain.UserID, except domain.SessionID) ([]domain.SessionID, error) {
	f.calls = append(f.calls, "RevokeSessions")
	if err := f.accountErrs["RevokeSessions"]; err != nil {
		return nil, err
	}
	var revoked []domain.SessionID
	for credential, s := range f.sessions.byCredential {
		if s.UserID == user && s.ID != except {
			revoked = append(revoked, s.ID)
			delete(f.sessions.byCredential, credential)
		}
	}
	return revoked, nil
}

func (f *fakeStore) ConsumeSecretReset(_ context.Context, credential string, now time.Time) (domain.SecretReset, bool, error) {
	f.calls = append(f.calls, "ConsumeSecretReset")
	if err := f.accountErrs["ConsumeSecretReset"]; err != nil {
		return domain.SecretReset{}, false, err
	}
	for user, r := range f.resets.byUser {
		if r.credential == credential && now.Before(r.expiresAt) {
			delete(f.resets.byUser, user)
			return domain.SecretReset{UserID: user, ExpiresAt: r.expiresAt}, true, nil
		}
	}
	return domain.SecretReset{}, false, nil
}

func (f *fakeStore) ConsumeContactChange(_ context.Context, credential string, user domain.UserID, now time.Time) (domain.ContactChange, bool, error) {
	f.calls = append(f.calls, "ConsumeContactChange")
	if err := f.accountErrs["ConsumeContactChange"]; err != nil {
		return domain.ContactChange{}, false, err
	}
	c, found := f.changes.byUser[user]
	if !found || c.credential != credential || !now.Before(c.expiresAt) {
		return domain.ContactChange{}, false, nil
	}
	delete(f.changes.byUser, user)
	return domain.ContactChange{UserID: user, NewContact: domain.RestoreContact(c.newContact), ExpiresAt: c.expiresAt}, true, nil
}

func (f *fakeStore) ReplaceContact(_ context.Context, user domain.UserID, contact domain.Contact) error {
	f.calls = append(f.calls, "ReplaceContact")
	if err := f.accountErrs["ReplaceContact"]; err != nil {
		return err
	}
	if _, taken := f.accounts.accounts[contact.String()]; taken {
		return port.ErrContactTaken
	}
	previous := f.accounts.contactOf(user)
	account := f.accounts.accounts[previous]
	delete(f.accounts.accounts, previous)
	f.accounts.accounts[contact.String()] = account
	return nil
}

func (f *fakeStore) DiscardSecretResets(_ context.Context, user domain.UserID) error {
	f.calls = append(f.calls, "DiscardSecretResets")
	if err := f.accountErrs["DiscardSecretResets"]; err != nil {
		return err
	}
	delete(f.resets.byUser, user)
	return nil
}

// fakePending は、port.PendingNotices の、テスト用の実装である。
type fakePending struct {
	held     []domain.PendingNotice
	capacity int
}

func (f *fakePending) Hold(_ context.Context, notice domain.PendingNotice) bool {
	if len(f.held) >= f.capacity {
		return false
	}
	f.held = append(f.held, notice)
	return true
}

func (f *fakePending) Take(_ context.Context) (domain.PendingNotice, bool) {
	if len(f.held) == 0 {
		return domain.PendingNotice{}, false
	}
	notice := f.held[0]
	f.held = f.held[1:]
	return notice, true
}

func (w *world) noticeDispatcher() *NoticeDispatcher {
	return NewNoticeDispatcher(w.users, w.resets, w.changes, w.pending, w.credentials, w.notices, w.events)
}

func (w *world) secretResetRequester() *SecretResetRequester {
	return NewSecretResetRequester(w.pending, w.limiter, w.rules, w.clock, w.events)
}

func (w *world) secretResetCompleter() *SecretResetCompleter {
	return NewSecretResetCompleter(w.resets, w.users, w.common, w.hasher, w.store, w.connections, w.announcer(), w.limiter, w.rules, w.clock, w.events)
}

func (w *world) reauthenticator() *Reauthenticator {
	return NewReauthenticator(w.users, w.hasher, w.limiter, w.rules, w.clock)
}

func (w *world) secretChanger() *SecretChanger {
	return NewSecretChanger(w.gate, w.reauthenticator(), w.common, w.hasher, w.store, w.connections, w.announcer(), w.clock, w.events)
}

func (w *world) ownContactReader() *OwnContactReader {
	return NewOwnContactReader(w.gate, w.users, w.events)
}

func (w *world) contactChangeRequester() *ContactChangeRequester {
	return NewContactChangeRequester(w.gate, w.reauthenticator(), w.changes, w.pending, w.limiter, w.rules, w.clock, w.events)
}

func (w *world) contactChangeCompleter() *ContactChangeCompleter {
	return NewContactChangeCompleter(w.gate, w.store, w.clock, w.events)
}

// placeAliceReset は、alice の、再設定の申し込みを置く。
func (w *world) placeAliceReset(credential string) {
	w.resets.byUser[alice.ID] = fakeSignup{credential: credential, expiresAt: testNow.Add(domain.SecretResetLifetime)}
}

// putAliceChange は、alice の、連絡先の変更の申し込みを置く。
func (w *world) putAliceChange(credential, newContact string) {
	w.changes.byUser[alice.ID] = fakeContactChange{newContact: newContact, credential: credential, expiresAt: testNow.Add(domain.ContactChangeLifetime)}
}
