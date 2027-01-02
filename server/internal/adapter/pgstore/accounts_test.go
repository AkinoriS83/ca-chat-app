package pgstore

import (
	"bytes"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 出力ポート Accounts の、操作の約束を確かめる(ADR-0001「決定」)。連絡先と、識別名は、実行ごとに異なる値とする。

// farFuture は、ほかのテストの、期限を過ぎた対象を消す操作に、当たらない期限。
var farFuture = time.Date(2100, 1, 2, 3, 4, 5, 678901000, time.UTC)

func newContact(t *testing.T) domain.Contact {
	t.Helper()
	contact, err := domain.NewContact("c-" + randomHex(t, 8) + "@example.test")
	if err != nil {
		t.Fatal(err)
	}
	return contact
}

func newHandle(t *testing.T) domain.Handle {
	t.Helper()
	handle, err := domain.NewHandle("h_" + randomHex(t, 8))
	if err != nil {
		t.Fatal(err)
	}
	return handle
}

func newTokenHash(t *testing.T) domain.TokenHash {
	t.Helper()
	token, err := domain.ParseToken(randomHex(t, 32))
	if err != nil {
		t.Fatal(err)
	}
	return token.Hash()
}

func mustDisplayName(t *testing.T, raw string) domain.DisplayName {
	t.Helper()
	name, err := domain.NewDisplayName(raw)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// 保管する秘密の値。mustRegister が作る利用者の秘密は、testSecret である。
var (
	testSecret  = domain.RestoreStoredSecret("$test$計算した値の代わり")
	otherSecret = domain.RestoreStoredSecret("$test$別の値")
	thirdSecret = domain.RestoreStoredSecret("$test$さらに別の値")
)

// mustApply は、申し込みを保管して、その資格の計算した値を返す。
func mustApply(t *testing.T, s *Store, contact domain.Contact) domain.TokenHash {
	t.Helper()
	token := newTokenHash(t)
	if err := s.SaveApplication(ctx, contact, token, farFuture); err != nil {
		t.Fatal(err)
	}
	return token
}

// complete は、登録を完了する操作を、決まった表示名と、秘密の値で呼ぶ。
func complete(t *testing.T, s *Store, token domain.TokenHash, handle domain.Handle) outport.RegistrationResult {
	t.Helper()
	result, err := s.CompleteRegistration(ctx, token, handle, mustDisplayName(t, "名前"), testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// mustRegister は、利用者を作って返す。
func mustRegister(t *testing.T, s *Store) (domain.Contact, domain.User) {
	t.Helper()
	contact, handle := newContact(t), newHandle(t)
	if result := complete(t, s, mustApply(t, s, contact), handle); result != outport.RegistrationCompleted {
		t.Fatalf("利用者を作れない: %v", result)
	}
	user, found, err := s.FindByHandle(ctx, handle)
	if err != nil || !found {
		t.Fatalf("作った利用者を引けない: %v %v", found, err)
	}
	return contact, user
}

func applicationExists(t *testing.T, s *Store, token domain.TokenHash) bool {
	t.Helper()
	_, found, err := s.FindApplication(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// AUTH-11: 申し込みを除き、その連絡先の利用者を作る。連絡先、識別名、識別子の、どれからも引ける。
func TestCompleteRegistration(t *testing.T) {
	s := openTestStore(t)
	contact, handle, token := newContact(t), newHandle(t), newTokenHash(t)
	// 前後の空白、画面の記述として解釈されうる文字、基本多言語面の外の文字を含む。揃えずに、保管する。
	name := mustDisplayName(t, " <b>😀</b>' ")

	if _, _, found, err := s.FindByContact(ctx, contact); err != nil || found {
		t.Fatalf("登録の前に、利用者が居る: %v %v", found, err)
	}
	if err := s.SaveApplication(ctx, contact, token, farFuture); err != nil {
		t.Fatal(err)
	}
	app, found, err := s.FindApplication(ctx, token)
	if err != nil || !found {
		t.Fatalf("申し込みを引けない: %v %v", found, err)
	}
	if app.Contact != contact || !app.ExpiresAt.Equal(farFuture) || app.ExpiresAt.Location() != time.UTC {
		t.Errorf("引いた申し込みが違う: %+v", app)
	}
	// 申し込みだけでは、利用者は居ない。
	if _, _, found, err := s.FindByContact(ctx, contact); err != nil || found {
		t.Fatalf("申し込みだけで、利用者が居る: %v %v", found, err)
	}

	result, err := s.CompleteRegistration(ctx, token, handle, name, testSecret)
	if err != nil || result != outport.RegistrationCompleted {
		t.Fatalf("完了しない: %v %v", result, err)
	}
	if applicationExists(t, s, token) {
		t.Error("完了の後に、申し込みが残っている")
	}

	user, secret, found, err := s.FindByContact(ctx, contact)
	if err != nil || !found {
		t.Fatalf("連絡先から引けない: %v %v", found, err)
	}
	if user.ID == "" || user.Handle != handle || user.DisplayName != name || secret != testSecret {
		t.Errorf("引いた利用者が違う: %+v", user)
	}
	if byHandle, found, err := s.FindByHandle(ctx, handle); err != nil || !found || byHandle != user {
		t.Errorf("識別名から引いた利用者が違う: %+v %v %v", byHandle, found, err)
	}
	if byID, found, err := s.FindByID(ctx, user.ID); err != nil || !found || byID != user {
		t.Errorf("識別子から引いた利用者が違う: %+v %v %v", byID, found, err)
	}
	// 同じ資格では、もう1度は、完了しない。
	if result := complete(t, s, token, newHandle(t)); result != outport.RegistrationApplicationGone {
		t.Errorf("使用済みの資格の結果が違う: %v", result)
	}
}

// 居ない利用者と、ない申し込みは、エラーとせず、found が false になる。識別名の一部では、引けない(CNV-04)。
func TestFindAbsentAccounts(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	part := domain.RestoreHandle(user.Handle.String()[:10])
	for _, handle := range []domain.Handle{newHandle(t), part} {
		if _, found, err := s.FindByHandle(ctx, handle); err != nil || found {
			t.Errorf("居ない識別名の結果が違う: %v %v", found, err)
		}
	}
	if _, found, err := s.FindByID(ctx, domain.UserID(newUUID(t))); err != nil || found {
		t.Errorf("居ない識別子の結果が違う: %v %v", found, err)
	}
	if applicationExists(t, s, newTokenHash(t)) {
		t.Error("ない申し込みが、見つかった")
	}
}

// 複数の識別子の利用者を、まとめて引く。居ない利用者は、含まれず、エラーにならない。識別子は、重なっていても、空でもよい。
func TestFindByIDs(t *testing.T) {
	s := openTestStore(t)
	_, first := mustRegister(t, s)
	_, second := mustRegister(t, s)
	_, other := mustRegister(t, s)
	absent := domain.UserID(newUUID(t))

	got, err := s.FindByIDs(ctx, []domain.UserID{second.ID, absent, first.ID, second.ID})
	if err != nil {
		t.Fatal(err)
	}
	if want := map[domain.UserID]domain.User{first.ID: first, second.ID: second}; !maps.Equal(got, want) {
		t.Errorf("引いた利用者が違う: got %+v, want %+v(指定していない利用者: %s)", got, want, other.ID)
	}
	for name, ids := range map[string][]domain.UserID{"空": {}, "nil": nil, "居ない": {absent}} {
		if got, err := s.FindByIDs(ctx, ids); err != nil || len(got) != 0 {
			t.Errorf("%s: 結果が違う: %+v %v", name, got, err)
		}
	}
}

// AUTH-08: 同じ連絡先の申し込みは、置き換わり、以前の資格は、使えなくなる。別の連絡先の申し込みは、変わらない。
func TestSaveApplicationReplaces(t *testing.T) {
	s := openTestStore(t)
	contact := newContact(t)
	other := mustApply(t, s, newContact(t))
	first := mustApply(t, s, contact)
	second := newTokenHash(t)
	expires := farFuture.Add(time.Hour)
	if err := s.SaveApplication(ctx, contact, second, expires); err != nil {
		t.Fatal(err)
	}

	if applicationExists(t, s, first) {
		t.Error("以前の資格が、使えるままである")
	}
	if app, found, err := s.FindApplication(ctx, second); err != nil || !found || app.Contact != contact || !app.ExpiresAt.Equal(expires) {
		t.Errorf("新しい申し込みが違う: %+v %v %v", app, found, err)
	}
	if !applicationExists(t, s, other) {
		t.Error("別の連絡先の申し込みが、なくなった")
	}
	if result := complete(t, s, first, newHandle(t)); result != outport.RegistrationApplicationGone {
		t.Errorf("以前の資格での、完了の結果が違う: %v", result)
	}
}

// AUTH-08: 同じ連絡先の、同時の保管でも、申し込みは、1つである。
func TestSaveApplicationConcurrently(t *testing.T) {
	s := openTestStore(t)
	contact := newContact(t)
	tokens := make([]domain.TokenHash, 8)
	for i := range tokens {
		tokens[i] = newTokenHash(t)
	}
	atOnce(len(tokens), func(i int) {
		if err := s.SaveApplication(ctx, contact, tokens[i], farFuture); err != nil {
			t.Error(err)
		}
	})
	remaining := 0
	for _, token := range tokens {
		if applicationExists(t, s, token) {
			remaining++
		}
	}
	if remaining != 1 {
		t.Errorf("申し込みの数が違う: %d", remaining)
	}
}

// AUTH-15、AUTH-17: 使われている連絡先と、識別名では、利用者を作らず、何も変えない。両方に当たる場合は、連絡先を返す。
func TestCompleteRegistrationTaken(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)

	freeContact := newContact(t)
	tests := []struct {
		name    string
		contact domain.Contact
		handle  domain.Handle
		want    outport.RegistrationResult
	}{
		{"識別名が使われている", freeContact, user.Handle, outport.RegistrationHandleTaken},
		{"連絡先が使われている", contact, newHandle(t), outport.RegistrationContactTaken},
		{"両方が使われている", contact, user.Handle, outport.RegistrationContactTaken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := mustApply(t, s, tt.contact)
			if got := complete(t, s, token, tt.handle); got != tt.want {
				t.Fatalf("結果が違う: got %v, want %v", got, tt.want)
			}
			if !applicationExists(t, s, token) {
				t.Error("申し込みが、残っていない")
			}
			if got, found, err := s.FindByHandle(ctx, user.Handle); err != nil || !found || got != user {
				t.Errorf("既に居る利用者が、変わった: %+v %v %v", got, found, err)
			}
		})
	}

	// 識別名を替えれば、同じ資格で、完了できる(AUTH-11)。
	token := mustApply(t, s, freeContact)
	complete(t, s, token, user.Handle)
	if got := complete(t, s, token, newHandle(t)); got != outport.RegistrationCompleted {
		t.Errorf("識別名を替えた後の結果が違う: %v", got)
	}
}

// AUTH-11: 同じ資格による、同時の要求のうち、利用者を作れるのは、1つである。
func TestCompleteRegistrationConcurrentlyWithSameToken(t *testing.T) {
	s := openTestStore(t)
	token := mustApply(t, s, newContact(t))
	handles := make([]domain.Handle, 8)
	for i := range handles {
		handles[i] = newHandle(t)
	}
	results := make([]outport.RegistrationResult, len(handles))
	atOnce(len(handles), func(i int) {
		var err error
		if results[i], err = s.CompleteRegistration(ctx, token, handles[i], mustDisplayName(t, "名前"), testSecret); err != nil {
			t.Error(err)
		}
	})
	wantOneCompleted(t, results, outport.RegistrationApplicationGone)
	users := 0
	for _, handle := range handles {
		if _, found, err := s.FindByHandle(ctx, handle); err != nil {
			t.Fatal(err)
		} else if found {
			users++
		}
	}
	if users != 1 {
		t.Errorf("作られた利用者の数が違う: %d", users)
	}
}

// AUTH-11、AUTH-17: 同じ識別名による、同時の要求のうち、利用者を作れるのは、1つである。ほかの申し込みは、残る。
func TestCompleteRegistrationConcurrentlyWithSameHandle(t *testing.T) {
	s := openTestStore(t)
	handle := newHandle(t)
	tokens := make([]domain.TokenHash, 8)
	for i := range tokens {
		tokens[i] = mustApply(t, s, newContact(t))
	}
	results := make([]outport.RegistrationResult, len(tokens))
	atOnce(len(tokens), func(i int) {
		var err error
		if results[i], err = s.CompleteRegistration(ctx, tokens[i], handle, mustDisplayName(t, "名前"), testSecret); err != nil {
			t.Error(err)
		}
	})
	wantOneCompleted(t, results, outport.RegistrationHandleTaken)
	for i, token := range tokens {
		if got, want := applicationExists(t, s, token), results[i] != outport.RegistrationCompleted; got != want {
			t.Errorf("%d 番目の申し込みの有無が違う: got %v, want %v", i, got, want)
		}
	}
}

// 申し込みの行を、先に除いたトランザクションがある間、後の操作は待つ。先のものが確定すれば、除けず、取り消されれば、除ける。
func TestCompleteRegistrationWaitsForEarlierTransaction(t *testing.T) {
	s := openTestStore(t)
	for _, tt := range []struct {
		name   string
		commit bool
		want   outport.RegistrationResult
	}{
		{"先のものが確定する", true, outport.RegistrationApplicationGone},
		{"先のものが取り消される", false, outport.RegistrationCompleted},
	} {
		t.Run(tt.name, func(t *testing.T) {
			token, handle := mustApply(t, s, newContact(t)), newHandle(t)
			done := make(chan outport.RegistrationResult, 1)
			err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
				if n, err := tx.Exec(ctx, `DELETE FROM applications WHERE token_hash = $1`, token[:]); err != nil || n != 1 {
					t.Errorf("行を除けない: %d %v", n, err)
				}
				go func() {
					result, err := s.CompleteRegistration(ctx, token, handle, domain.RestoreDisplayName("名前"), testSecret)
					if err != nil {
						t.Error(err)
					}
					done <- result
				}()
				select {
				case result := <-done:
					t.Errorf("先のものを、待たなかった: %v", result)
					done <- result
				case <-time.After(200 * time.Millisecond):
				}
				if tt.commit {
					return nil
				}
				return errNotRegistered
			})
			if (err == nil) != tt.commit {
				t.Fatal(err)
			}
			select {
			case result := <-done:
				if result != tt.want {
					t.Errorf("結果が違う: got %v, want %v", result, tt.want)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("後の操作が、終わらない")
			}
		})
	}
}

// AUTH-10: 期限が、渡した時刻以前の申し込みだけを除く。
// 期限と、渡す時刻は、実際の時刻より前にする。並行に走る、ほかのテストの申し込みを、消さないためである。
func TestDeleteExpiredApplications(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	save := func(expiresAt time.Time) domain.TokenHash {
		token := newTokenHash(t)
		if err := s.SaveApplication(ctx, newContact(t), token, expiresAt); err != nil {
			t.Fatal(err)
		}
		return token
	}
	before, at, after := save(now.Add(-time.Hour)), save(now), save(now.Add(time.Microsecond))
	if err := s.DeleteExpiredApplications(ctx, now); err != nil {
		t.Fatal(err)
	}
	if applicationExists(t, s, before) || applicationExists(t, s, at) {
		t.Error("期限を過ぎた申し込みが、残っている")
	}
	if !applicationExists(t, s, after) {
		t.Error("期限より前の申し込みが、除かれた")
	}
}

// CMN-04: 処理の失敗のエラーの文面に、入力の値を含めない。
func TestAccountErrorsDoNotContainInput(t *testing.T) {
	s := openTestStore(t)
	contact, handle, token := newContact(t), newHandle(t), newTokenHash(t)
	id := newUUID(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, byIDs := s.FindByIDs(ctx, []domain.UserID{domain.UserID(id)})
	_, _, _, byContact := s.FindByContact(ctx, contact)
	_, _, byHandle := s.FindByHandle(ctx, handle)
	_, completed := s.CompleteRegistration(ctx, token, handle, domain.RestoreDisplayName("himitsu-name"), testSecret)
	for i, err := range []error{byIDs, byContact, byHandle, completed, s.SaveApplication(ctx, contact, token, farFuture)} {
		if err == nil {
			t.Fatalf("%d 番目が、失敗しなかった", i)
		}
		for _, value := range []string{id, contact.String(), handle.String(), "himitsu-name", testSecret.String()} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("エラーの文面が、入力の値を含む: %q", err.Error())
			}
		}
	}
}

// BYTEA の列は、どのバイトの値も、そのまま読み書きできる。
func TestTokenHashIsStoredAsBytes(t *testing.T) {
	s := openTestStore(t)
	contact := newContact(t)
	hash := newTokenHash(t)
	copy(hash[:], []byte{0x00, 0xff, '\\', '\'', 0x80, 0x00})
	if err := s.SaveApplication(ctx, contact, hash, farFuture); err != nil {
		t.Fatal(err)
	}
	var got []byte
	found, err := s.db.QueryRow(ctx, `SELECT token_hash FROM applications WHERE contact = $1`, contact.String()).Scan(&got)
	if err != nil || !found || !bytes.Equal(got, hash[:]) {
		t.Errorf("got %x (%v %v), want %x", got, found, err, hash)
	}
}

// atOnce は、n 個の処理を、揃えて始め、すべてが終わるのを待つ。
func atOnce(n int, fn func(i int)) {
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			fn(i)
		}()
	}
	close(start)
	wg.Wait()
}

// wantOneCompleted は、1つだけが、利用者を作り、ほかが、すべて rest であることを確かめる。
func wantOneCompleted(t *testing.T, results []outport.RegistrationResult, rest outport.RegistrationResult) {
	t.Helper()
	completed := 0
	for i, result := range results {
		switch result {
		case outport.RegistrationCompleted:
			completed++
		case rest:
		default:
			t.Errorf("%d 番目の結果が違う: %v", i, result)
		}
	}
	if completed != 1 {
		t.Errorf("利用者を作った数が違う: %d", completed)
	}
}
