package postgres

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// replace は、置き換えのトランザクションを、直列にしてから、fn で行う。
func replace(ctx context.Context, store *Store, user domain.UserID, fn func(w port.AccountWriter) error) error {
	return store.InAccountTransaction(ctx, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.SerializeReplacements(ctx, user); err != nil {
			return err
		}
		return fn(w)
	})
}

// placeReset は、再設定の申し込みを置く。
func placeReset(t *testing.T, store *Store, contact, credential string, expiresAt time.Time) domain.UserID {
	t.Helper()
	user, placed, err := store.SecretResets().PlaceForContact(context.Background(), domain.RestoreContact(contact), credential, expiresAt)
	if err != nil || !placed {
		t.Fatalf("申し込みを置けない: %v, %v", placed, err)
	}
	return user
}

// ADR-046: 本人の、利用者、連絡先、保管した秘密を、識別子で読む。
func TestFindAccount(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")

	account, found, err := store.FindAccount(ctx, alice.ID)
	if err != nil || !found {
		t.Fatalf("見つからない: %v, %v", found, err)
	}
	if account.User != alice || account.Contact.String() != "alice@example.com" || account.Secret != "stored-hash-of-alice" {
		t.Fatalf("読んだ値が違う: %+v", account)
	}
	if _, found, err := store.FindAccount(ctx, "00000000-0000-4000-8000-000000000099"); err != nil || found {
		t.Fatalf("居ない利用者: %v, %v", found, err)
	}
}

// SC-01、SC-02、SC-04: 再設定の申し込みは、連絡先が登録されている場合にだけ置かれ、以前のものを置き換える。
func TestSecretResets_PlaceForContact(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	resets := store.SecretResets()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	putSignup(t, store, "pending@example.com", "signup-credential", testNow.Add(time.Hour))

	for _, contact := range []string{"nobody@example.com", "pending@example.com"} {
		if _, placed, err := resets.PlaceForContact(ctx, domain.RestoreContact(contact), "c-"+contact, testNow.Add(time.Hour)); err != nil || placed {
			t.Fatalf("%s: 置かれた: %v, %v", contact, placed, err)
		}
	}
	if countRows(t, pool, "secret_resets") != 0 {
		t.Fatal("登録されていない連絡先で、申し込みが置かれた")
	}

	if user := placeReset(t, store, "alice@example.com", "first", testNow.Add(time.Hour)); user != alice.ID {
		t.Fatalf("利用者が違う: %q", user)
	}
	placeReset(t, store, "alice@example.com", "second", testNow.Add(2*time.Hour))

	if countRows(t, pool, "secret_resets") != 1 {
		t.Fatal("置き換わっていない")
	}
	if _, found, err := resets.Find(ctx, "first", testNow); err != nil || found {
		t.Fatalf("以前の資格が、使える: %v, %v", found, err)
	}
	reset, found, err := resets.Find(ctx, "second", testNow)
	if err != nil || !found || reset.UserID != alice.ID || !reset.ExpiresAt.Equal(testNow.Add(2*time.Hour)) {
		t.Fatalf("新しい資格が、使えない: %+v, %v, %v", reset, found, err)
	}
}

// SC-05、SC-30: 再設定の申し込みは、期限の直前には使え、期限には使えない。使用済みにすると、使えない。
// 片付けは、期限を過ぎたものだけを消す。
func TestSecretResets_ExpiryAndConsume(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	resets := store.SecretResets()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	bob := mustUser(t, store, "bob@example.com", "bob", "Bob")
	expiresAt := testNow.Add(time.Hour)
	placeReset(t, store, "alice@example.com", "alice-reset", expiresAt)
	placeReset(t, store, "bob@example.com", "bob-reset", expiresAt.Add(time.Microsecond))
	justBefore := expiresAt.Add(-time.Microsecond)

	if _, found, _ := resets.Find(ctx, "alice-reset", justBefore); !found {
		t.Fatal("期限の直前に、使えない")
	}
	if _, found, _ := resets.Find(ctx, "alice-reset", expiresAt); found {
		t.Fatal("期限に、使える")
	}
	var consumed bool
	err := replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		var err error
		_, consumed, err = w.ConsumeSecretReset(ctx, "alice-reset", expiresAt)
		return err
	})
	if err != nil || consumed {
		t.Fatalf("期限に、使用済みにできる: %v, %v", consumed, err)
	}

	if err := resets.DeleteExpired(ctx, justBefore); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, pool, "secret_resets"); got != 2 {
		t.Fatalf("期限の前の申し込みを、消した: %d", got)
	}
	if err := resets.DeleteExpired(ctx, expiresAt); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, pool, "secret_resets"); got != 1 {
		t.Fatalf("期限を過ぎた申し込みだけを、消していない: %d", got)
	}

	var reset domain.SecretReset
	err = replace(ctx, store, bob.ID, func(w port.AccountWriter) error {
		var err error
		reset, consumed, err = w.ConsumeSecretReset(ctx, "bob-reset", expiresAt)
		return err
	})
	if err != nil || !consumed || reset.UserID != bob.ID {
		t.Fatalf("使用済みにできない: %+v, %v, %v", reset, consumed, err)
	}
	if _, found, _ := resets.Find(ctx, "bob-reset", testNow); found {
		t.Fatal("使用済みの資格が、使える")
	}
}

// SC-05: 同じ資格での完了が、同時に行われた場合、申し込みを使えるのは、1つである。
func TestConsumeSecretReset_Concurrent(t *testing.T) {
	store, _ := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	placeReset(t, store, "alice@example.com", "alice-reset", testNow.Add(time.Hour))

	const n = 8
	var wg sync.WaitGroup
	consumed := make([]bool, n)
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = replace(context.Background(), store, alice.ID, func(w port.AccountWriter) error {
				var err error
				_, consumed[i], err = w.ConsumeSecretReset(context.Background(), "alice-reset", testNow)
				return err
			})
		}()
	}
	wg.Wait()
	count := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		if consumed[i] {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("使えた数が違う: %d", count)
	}
}

// SC-07、SC-10: ログイン状態は、利用者から引いて、除くものを除き、無効にする。他の利用者のものは、変わらない。
// 秘密の置き換えと、ともに行う。fn がエラーを返すと、どちらも取り消される(SC-08)。
func TestReplaceSecretAndRevokeSessions(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	sessions := store.Sessions()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	bob := mustUser(t, store, "bob@example.com", "bob", "Bob")
	var aliceSessions []domain.Session
	for _, c := range []string{"a1", "a2", "a3"} {
		s, _, err := sessions.Create(ctx, c, alice.ID, "stored-hash-of-alice", testNow.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		aliceSessions = append(aliceSessions, s)
	}
	if _, _, err := sessions.Create(ctx, "b1", bob.ID, "stored-hash-of-bob", testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	// 失敗させると、秘密も、ログイン状態も、変わらない。
	errFail := errors.New("fail")
	err := replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		if err := w.ReplaceSecret(ctx, alice.ID, "new-hash"); err != nil {
			return err
		}
		if _, err := w.RevokeSessions(ctx, alice.ID, ""); err != nil {
			return err
		}
		return errFail
	})
	if !errors.Is(err, errFail) {
		t.Fatal(err)
	}
	if account, _, _ := store.FindAccount(ctx, alice.ID); account.Secret != "stored-hash-of-alice" || countRows(t, pool, "sessions") != 4 {
		t.Fatal("取り消されていない")
	}

	var revoked []domain.SessionID
	var unchanged, valid bool
	err = replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		var err error
		if valid, err = w.ConfirmSession(ctx, aliceSessions[0].ID, testNow); err != nil {
			return err
		}
		if unchanged, err = w.ConfirmSecret(ctx, alice.ID, "stored-hash-of-alice"); err != nil {
			return err
		}
		if err := w.ReplaceSecret(ctx, alice.ID, "new-hash"); err != nil {
			return err
		}
		revoked, err = w.RevokeSessions(ctx, alice.ID, aliceSessions[0].ID)
		return err
	})
	if err != nil || !valid || !unchanged {
		t.Fatalf("置き換えられない: %v, %v, %v", valid, unchanged, err)
	}
	slices.Sort(revoked)
	want := []domain.SessionID{aliceSessions[1].ID, aliceSessions[2].ID}
	slices.Sort(want)
	if !slices.Equal(revoked, want) {
		t.Fatalf("無効にしたログイン状態が違う: %v", revoked)
	}
	if account, _, _ := store.FindAccount(ctx, alice.ID); account.Secret != "new-hash" {
		t.Fatal("秘密が、置き換わっていない")
	}
	for credential, wantFound := range map[string]bool{"a1": true, "a2": false, "a3": false, "b1": true} {
		if _, _, found, _ := sessions.Find(ctx, credential, testNow); found != wantFound {
			t.Fatalf("%s: found = %v", credential, found)
		}
	}

	// 確かめ直し: 置き換わった秘密と、無効にしたログイン状態、期限を過ぎたログイン状態。
	err = replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		var err error
		if unchanged, err = w.ConfirmSecret(ctx, alice.ID, "stored-hash-of-alice"); err != nil || unchanged {
			t.Errorf("以前の秘密のままと、判定した: %v", err)
		}
		if valid, err = w.ConfirmSession(ctx, aliceSessions[1].ID, testNow); err != nil || valid {
			t.Errorf("無効にしたログイン状態を、有効と判定した: %v", err)
		}
		if valid, err = w.ConfirmSession(ctx, aliceSessions[0].ID, testNow.Add(time.Hour)); err != nil || valid {
			t.Errorf("期限のログイン状態を、有効と判定した: %v", err)
		}
		// 除くものがなければ、すべてを無効にする。
		revoked, err = w.RevokeSessions(ctx, alice.ID, "")
		return err
	})
	if err != nil || len(revoked) != 1 || revoked[0] != aliceSessions[0].ID {
		t.Fatalf("すべてを無効にしていない: %v, %v", revoked, err)
	}
}

// SC-15〜SC-21: 連絡先の変更の申し込みは、利用者ごとに、最後の1つである。完了は、資格と利用者が、ともに一致する
// 申し込みだけを、使用済みにする。
func TestContactChanges_PutAndConsume(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	changes := store.ContactChanges()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	bob := mustUser(t, store, "bob@example.com", "bob", "Bob")
	expiresAt := testNow.Add(24 * time.Hour)
	put := func(user domain.UserID, contact, credential string, at time.Time) {
		t.Helper()
		if err := changes.Put(ctx, user, domain.RestoreContact(contact), credential, at); err != nil {
			t.Fatal(err)
		}
	}
	consume := func(credential string, user domain.UserID, now time.Time) (domain.ContactChange, bool) {
		t.Helper()
		var change domain.ContactChange
		var found bool
		err := replace(ctx, store, user, func(w port.AccountWriter) error {
			var err error
			change, found, err = w.ConsumeContactChange(ctx, credential, user, now)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return change, found
	}

	put(alice.ID, "first@example.com", "first", expiresAt)
	put(alice.ID, "second@example.com", "second", expiresAt)
	// 同じ連絡先への申し込みを、複数の利用者が持てる(SC-17)。
	put(bob.ID, "second@example.com", "bob-change", expiresAt)
	if countRows(t, pool, "contact_changes") != 2 {
		t.Fatal("置き換わっていない")
	}
	if _, found := consume("first", alice.ID, testNow); found {
		t.Fatal("以前の資格が、使える")
	}
	// 別の利用者の申し込みによる資格(SC-16)。
	if _, found := consume("bob-change", alice.ID, testNow); found {
		t.Fatal("別の利用者の資格が、使える")
	}
	if _, found := consume("second", alice.ID, expiresAt); found {
		t.Fatal("期限に、使える")
	}
	change, found := consume("second", alice.ID, expiresAt.Add(-time.Microsecond))
	if !found || change.UserID != alice.ID || change.NewContact.String() != "second@example.com" || !change.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("期限の直前に、使えない: %+v, %v", change, found)
	}
	if _, found := consume("second", alice.ID, testNow); found {
		t.Fatal("使用済みの資格が、使える")
	}

	if err := changes.Discard(ctx, bob.ID); err != nil {
		t.Fatal(err)
	}
	if err := changes.Discard(ctx, bob.ID); err != nil {
		t.Fatal("なくても、何もしないことになっていない:", err)
	}
	put(alice.ID, "third@example.com", "third", expiresAt)
	put(bob.ID, "fourth@example.com", "fourth", expiresAt.Add(time.Microsecond))
	if err := changes.DeleteExpired(ctx, expiresAt); err != nil {
		t.Fatal(err)
	}
	if got := countRows(t, pool, "contact_changes"); got != 1 {
		t.Fatalf("期限を過ぎた申し込みだけを、消していない: %d", got)
	}
}

// SC-20、SC-21: 連絡先の置き換え。登録済みの連絡先では、port.ErrContactTaken になり、取り消される。
// 置き換えると、以前の連絡先は、保管データに残らず、他の人が、登録に使える。再設定の申し込みは、消せる。
func TestReplaceContact(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	mustUser(t, store, "bob@example.com", "bob", "Bob")
	placeReset(t, store, "alice@example.com", "alice-reset", testNow.Add(time.Hour))
	if err := store.ContactChanges().Put(ctx, alice.ID, domain.RestoreContact("bob@example.com"), "to-bob", testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	err := replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		if _, _, err := w.ConsumeContactChange(ctx, "to-bob", alice.ID, testNow); err != nil {
			return err
		}
		return w.ReplaceContact(ctx, alice.ID, domain.RestoreContact("bob@example.com"))
	})
	if !errors.Is(err, port.ErrContactTaken) {
		t.Fatalf("port.ErrContactTaken を返さなかった: %v", err)
	}
	// 取り消されるため、申し込みは、使用済みにならない(ADR-044 の Consequences)。
	if countRows(t, pool, "contact_changes") != 1 {
		t.Fatal("取り消されていない")
	}

	err = replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		if err := w.ReplaceContact(ctx, alice.ID, domain.RestoreContact("alice-new@example.com")); err != nil {
			return err
		}
		return w.DiscardSecretResets(ctx, alice.ID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if account, _, _ := store.FindAccount(ctx, alice.ID); account.Contact.String() != "alice-new@example.com" {
		t.Fatalf("置き換わっていない: %+v", account)
	}
	if countRows(t, pool, "secret_resets") != 0 {
		t.Fatal("再設定の申し込みが、残った")
	}
	for _, table := range []string{"users", "secret_resets", "contact_changes", "signups"} {
		requireNoRowContains(t, pool, table, "alice@example.com")
	}
	// 以前の連絡先は、他の人が、登録に使える。
	mustUser(t, store, "alice@example.com", "dave", "Dave")
}

// SC-20: 同じ連絡先を、2人の連絡先とする置き換えが、同時に行われた場合、完了するのは、1つである。
func TestReplaceContact_Concurrent(t *testing.T) {
	store, _ := newTestStore(t)
	const n = 6
	users := make([]domain.User, n)
	for i := range users {
		name := "user" + string(rune('a'+i))
		users[i] = mustUser(t, store, name+"@example.com", name, name)
	}
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = replace(context.Background(), store, users[i].ID, func(w port.AccountWriter) error {
				return w.ReplaceContact(context.Background(), users[i].ID, domain.RestoreContact("same@example.com"))
			})
		}()
	}
	wg.Wait()
	completed := 0
	for _, err := range errs {
		switch {
		case err == nil:
			completed++
		case !errors.Is(err, port.ErrContactTaken):
			t.Fatal(err)
		}
	}
	if completed != 1 {
		t.Fatalf("完了した数が違う: %d", completed)
	}
}

// SC-29: 再設定と、連絡先の変更の資格も、要約で保管する。
func TestRequestCredentials_AreStoredAsDigests(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	placeReset(t, store, "alice@example.com", "MARKER-reset-credential", testNow.Add(time.Hour))
	if err := store.ContactChanges().Put(ctx, alice.ID, domain.RestoreContact("new@example.com"), "MARKER-change-credential", testNow.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"secret_resets", "contact_changes"} {
		var digest []byte
		if err := pool.QueryRow(ctx, "SELECT credential_digest FROM "+table).Scan(&digest); err != nil {
			t.Fatal(err)
		}
		if len(digest) != 32 || bytes.Contains(digest, []byte("MARKER")) {
			t.Fatalf("%s: 保管した値が、要約でない", table)
		}
		requireNoRowContains(t, pool, table, "MARKER")
	}
}
