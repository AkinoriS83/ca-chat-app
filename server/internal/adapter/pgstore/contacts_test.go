package pgstore

import (
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 出力ポート Accounts のうち、プロフィールと、連絡先を置き換える操作の約束を確かめる(ADR-0001「決定」)。

// mustChange は、連絡先の変更の申し込みを保管して、その資格の計算した値を返す。
func mustChange(t *testing.T, s *Store, user domain.UserID, newContact domain.Contact) domain.TokenHash {
	t.Helper()
	token := newTokenHash(t)
	if err := s.SaveContactChange(ctx, user, newContact, token, farFuture); err != nil {
		t.Fatal(err)
	}
	return token
}

func changeExists(t *testing.T, s *Store, user domain.UserID, token domain.TokenHash) bool {
	t.Helper()
	_, found, err := s.FindContactChange(ctx, user, token)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func wantUser(t *testing.T, s *Store, want domain.User) {
	t.Helper()
	if got, found, err := s.FindByID(ctx, want.ID); err != nil || !found || got != want {
		t.Errorf("保管したプロフィールが違う: %v %v", found, err)
	}
}

func wantContact(t *testing.T, s *Store, user domain.UserID, want domain.Contact) {
	t.Helper()
	if contactOf(t, s, user) != want {
		t.Error("保管した連絡先が違う")
	}
}

// mustUpdate は、プロフィールを置き換える操作を呼ぶ。goroutine の中からも、呼ぶ。
func mustUpdate(t *testing.T, s *Store, user domain.UserID, handle *domain.Handle, name *domain.DisplayName) (domain.User, outport.ProfileUpdateResult) {
	t.Helper()
	updated, result, err := s.UpdateProfile(ctx, user, handle, name)
	if err != nil {
		t.Error(err)
	}
	return updated, result
}

// AUTH-43: 渡された項目だけを置き換え、置き換えた後の利用者を返す。現在の値と同じ値を、受け付ける。ほかの利用者は、変わらない。
func TestUpdateProfile(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	first, second := newHandle(t), newHandle(t)
	name, other := mustDisplayName(t, " <b>😀</b>' "), mustDisplayName(t, "別の名前")
	for _, tt := range []struct {
		label  string
		handle *domain.Handle
		name   *domain.DisplayName
		want   domain.User
	}{
		{"識別名だけ", &first, nil, domain.User{ID: user.ID, Handle: first, DisplayName: user.DisplayName}},
		{"表示名だけ", nil, &name, domain.User{ID: user.ID, Handle: first, DisplayName: name}},
		{"両方", &second, &other, domain.User{ID: user.ID, Handle: second, DisplayName: other}},
		{"現在の値と同じ値", &second, &other, domain.User{ID: user.ID, Handle: second, DisplayName: other}},
	} {
		got, result := mustUpdate(t, s, user.ID, tt.handle, tt.name)
		if result != outport.ProfileUpdated || got != tt.want {
			t.Errorf("%s: 結果が違う: %v", tt.label, result)
		}
		wantUser(t, s, tt.want)
	}
	wantUser(t, s, another)
	wantSecret(t, s, user.ID, testSecret)
	wantContact(t, s, user.ID, contact)

	// 以前の識別名は、どの利用者にも当たらず、編集と、登録の完了に使える。
	for _, old := range []domain.Handle{user.Handle, first} {
		if _, found, err := s.FindByHandle(ctx, old); err != nil || found {
			t.Errorf("以前の識別名が、残っている: %v %v", found, err)
		}
	}
	if _, result := mustUpdate(t, s, another.ID, &first, nil); result != outport.ProfileUpdated {
		t.Errorf("以前の識別名を、編集に使えない: %v", result)
	}
	if result := complete(t, s, mustApply(t, s, newContact(t)), user.Handle); result != outport.RegistrationCompleted {
		t.Errorf("以前の識別名を、登録に使えない: %v", result)
	}

	if _, result, err := s.UpdateProfile(ctx, domain.UserID(newUUID(t)), nil, &name); err == nil || result != 0 {
		t.Errorf("居ない利用者の結果が違う: %v %v", result, err)
	}
}

// AUTH-43、AUTH-48: 識別名が、ほかの利用者に使われている場合は、表示名も、変わらない。当たった値は、返らない。
func TestUpdateProfileHandleTaken(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	name := mustDisplayName(t, "新しい名前")
	got, result := mustUpdate(t, s, user.ID, &another.Handle, &name)
	if result != outport.ProfileHandleTaken || got != (domain.User{}) {
		t.Errorf("結果が違う: %v", result)
	}
	wantUser(t, s, user)
	wantUser(t, s, another)
}

// AUTH-43: 同じ識別名を求める、同時の編集と、登録の完了のうち、通るのは、1つである。
func TestSameHandleConcurrently(t *testing.T) {
	s := openTestStore(t)
	for range 10 {
		handle := newHandle(t)
		users, tokens := make([]domain.User, 4), make([]domain.TokenHash, 4)
		for i := range users {
			_, users[i] = mustRegister(t, s)
			tokens[i] = mustApply(t, s, newContact(t))
		}
		passed := make([]bool, len(users)+len(tokens))
		atOnce(len(passed), func(i int) {
			if i < len(users) {
				_, result := mustUpdate(t, s, users[i].ID, &handle, nil)
				passed[i] = result == outport.ProfileUpdated
				return
			}
			result, err := s.CompleteRegistration(ctx, tokens[i-len(users)], handle, domain.RestoreDisplayName("名前"), testSecret)
			if err != nil {
				t.Error(err)
			}
			passed[i] = result == outport.RegistrationCompleted
		})
		wantOnePassed(t, passed)
	}
}

func wantOnePassed(t *testing.T, passed []bool) {
	t.Helper()
	count := 0
	for _, ok := range passed {
		if ok {
			count++
		}
	}
	if count != 1 {
		t.Errorf("通った数が違う: %v", passed)
	}
}

// AUTH-43: 確定していない、同じ識別名の登録と、編集は、先の確定を待ち、使われていることになる。エラーにならない。
func TestSameHandleWaits(t *testing.T) {
	s := openTestStore(t)
	t.Run("登録が先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		handle, contact := newHandle(t), newContact(t)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			_, err := tx.Exec(ctx, insertUser, contact.String(), handle.String(), "名前", testSecret.String())
			return err
		}, func() {
			if _, result := mustUpdate(t, s, user.ID, &handle, nil); result != outport.ProfileHandleTaken {
				t.Errorf("結果が違う: %v", result)
			}
		})
		wantUser(t, s, user)
	})
	t.Run("編集が先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		_, another := mustRegister(t, s)
		handle, token := newHandle(t), mustApply(t, s, newContact(t))
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			_, err := tx.Exec(ctx, updateProfile, string(user.ID), handle.String(), nil)
			return err
		}, func() {
			if _, result := mustUpdate(t, s, another.ID, &handle, nil); result != outport.ProfileHandleTaken {
				t.Errorf("編集の結果が違う: %v", result)
			}
			if result, err := s.CompleteRegistration(ctx, token, handle, domain.RestoreDisplayName("名前"), testSecret); err != nil || result != outport.RegistrationHandleTaken {
				t.Errorf("登録の結果が違う: %v %v", result, err)
			}
		})
	})
}

// AUTH-43、AUTH-40: 同じ利用者の、別の項目の編集と、秘密の変更が重なっても、どれも失われない。
func TestUpdateProfileKeepsOtherWrites(t *testing.T) {
	s := openTestStore(t)
	for range 10 {
		_, user := mustRegister(t, s)
		_, session := mustLogin(t, s, nil, user.ID, farFuture)
		handle, name := newHandle(t), mustDisplayName(t, "新しい名前")
		atOnce(3, func(i int) {
			switch i {
			case 0:
				mustUpdate(t, s, user.ID, &handle, nil)
			case 1:
				mustUpdate(t, s, user.ID, nil, &name)
			default:
				if got, err := s.ChangeSecret(ctx, user.ID, session.ID, testSecret, otherSecret); err != nil || got.Result != outport.SecretReplaced {
					t.Errorf("秘密が置き換わらない: %v %v", got.Result, err)
				}
			}
		})
		wantUser(t, s, domain.User{ID: user.ID, Handle: handle, DisplayName: name})
		wantSecret(t, s, user.ID, otherSecret)
	}
}

// AUTH-49: 申し込みを、資格と、利用者の両方から引ける。同じ利用者の申し込みは、置き換わり、別の利用者の申し込みは、変わらない。
// 申し込みだけでは、連絡先は、変わらない。
func TestSaveContactChange(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	newOne := newContact(t)
	// 別の利用者が、同じ連絡先へ申し込んでいてもよい。
	other := mustChange(t, s, another.ID, newOne)
	first := mustChange(t, s, user.ID, newOne)
	change, found, err := s.FindContactChange(ctx, user.ID, first)
	if want := (domain.ContactChange{User: user.ID, NewContact: newOne, ExpiresAt: farFuture}); err != nil || !found || change != want {
		t.Errorf("引いた申し込みが違う: %v %v", found, err)
	}
	if changeExists(t, s, another.ID, first) || changeExists(t, s, user.ID, newTokenHash(t)) {
		t.Error("ほかの利用者の資格か、当たらない資格で、引けた")
	}
	second := mustChange(t, s, user.ID, newContact(t))
	if changeExists(t, s, user.ID, first) || !changeExists(t, s, user.ID, second) || !changeExists(t, s, another.ID, other) {
		t.Error("再びの申し込みの後の、申し込みの有無が違う")
	}
	wantContact(t, s, user.ID, contact)

	// 除く。ない場合も、エラーにしない。
	for range 2 {
		if err := s.DeleteContactChange(ctx, user.ID); err != nil {
			t.Fatal(err)
		}
	}
	if changeExists(t, s, user.ID, second) || !changeExists(t, s, another.ID, other) {
		t.Error("除いた後の、申し込みの有無が違う")
	}
}

// AUTH-49: 同じ利用者の、同時の保管でも、申し込みは、1つである。
func TestSaveContactChangeConcurrently(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	tokens := make([]domain.TokenHash, 8)
	for i := range tokens {
		tokens[i] = newTokenHash(t)
	}
	newOne := newContact(t)
	atOnce(len(tokens), func(i int) {
		if err := s.SaveContactChange(ctx, user.ID, newOne, tokens[i], farFuture); err != nil {
			t.Error(err)
		}
	})
	remaining := make([]bool, len(tokens))
	for i, token := range tokens {
		remaining[i] = changeExists(t, s, user.ID, token)
	}
	wantOnePassed(t, remaining)
}

// AUTH-51、AUTH-34: 連絡先を置き換え、その利用者の、再設定の申し込みを除く。秘密と、ログイン状態は、変わらない。
// 以前の連絡先は、保管データに残らず、登録に使える。
func TestReplaceContact(t *testing.T) {
	s := openTestStore(t)
	old, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	session, _ := mustLogin(t, s, nil, user.ID, farFuture)
	reset, otherReset := mustApplyReset(t, s, user.ID), mustApplyReset(t, s, another.ID)
	newOne := newContact(t)
	token, otherToken := mustChange(t, s, user.ID, newOne), mustChange(t, s, another.ID, newContact(t))

	if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactReplaced {
		t.Fatalf("置き換わらない: %v %v", result, err)
	}
	if got, secret, found, err := s.FindByContact(ctx, newOne); err != nil || !found || got != user || secret != testSecret {
		t.Errorf("新しい連絡先で引いた利用者が違う: %v %v", found, err)
	}
	if _, _, found, err := s.FindByContact(ctx, old); err != nil || found {
		t.Errorf("以前の連絡先が、残っている: %v %v", found, err)
	}
	if !sessionExists(t, s, session) {
		t.Error("ログイン状態が、除かれた")
	}
	if resetExists(t, s, reset) || changeExists(t, s, user.ID, token) {
		t.Error("申し込みが、残っている")
	}
	if !resetExists(t, s, otherReset) || !changeExists(t, s, another.ID, otherToken) {
		t.Error("別の利用者の申し込みが、除かれた")
	}
	// 使用済みの資格。
	if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactChangeGone {
		t.Errorf("使用済みの資格の結果が違う: %v %v", result, err)
	}
	if result := complete(t, s, mustApply(t, s, old), newHandle(t)); result != outport.RegistrationCompleted {
		t.Errorf("以前の連絡先を、登録に使えない: %v", result)
	}
}

// AUTH-51、AUTH-57: 置き換えなかった場合は、何も変わらない。
func TestContactNotReplaced(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	taken, another := mustRegister(t, s)
	reset := mustApplyReset(t, s, user.ID)
	foreign := mustChange(t, s, another.ID, newContact(t))
	for name, tt := range map[string]struct {
		newContact domain.Contact
		token      func(own domain.TokenHash) domain.TokenHash
		want       outport.ContactReplaceResult
	}{
		"当たらない資格":   {newContact(t), func(domain.TokenHash) domain.TokenHash { return newTokenHash(t) }, outport.ContactChangeGone},
		"ほかの利用者の資格": {newContact(t), func(domain.TokenHash) domain.TokenHash { return foreign }, outport.ContactChangeGone},
		"使われている連絡先": {taken, func(own domain.TokenHash) domain.TokenHash { return own }, outport.ContactTaken},
	} {
		t.Run(name, func(t *testing.T) {
			own := mustChange(t, s, user.ID, tt.newContact)
			if result, err := s.ReplaceContact(ctx, user.ID, tt.token(own)); err != nil || result != tt.want {
				t.Errorf("結果が違う: %v %v, want %v", result, err, tt.want)
			}
			wantContact(t, s, user.ID, contact)
			wantContact(t, s, another.ID, taken)
			if !changeExists(t, s, user.ID, own) || !changeExists(t, s, another.ID, foreign) || !resetExists(t, s, reset) {
				t.Error("置き換えなかったのに、申し込みが、除かれた")
			}
		})
	}
}

// AUTH-51: 同じ資格による、同時の完了のうち、置き換えるのは、1つである。ほかは、申し込みがないことになる。
func TestReplaceContactConcurrentlyWithSameToken(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	newOne := newContact(t)
	token := mustChange(t, s, user.ID, newOne)
	passed := make([]bool, 8)
	atOnce(len(passed), func(i int) {
		result, err := s.ReplaceContact(ctx, user.ID, token)
		if err != nil || result != outport.ContactReplaced && result != outport.ContactChangeGone {
			t.Errorf("結果が違う: %v %v", result, err)
		}
		passed[i] = result == outport.ContactReplaced
	})
	wantOnePassed(t, passed)
	wantContact(t, s, user.ID, newOne)
}

// AUTH-51: 同じ連絡先への、別の利用者の置き換えと、登録の完了のうち、通るのは、1つである。
func TestSameContactConcurrently(t *testing.T) {
	s := openTestStore(t)
	for range 10 {
		newOne := newContact(t)
		users, tokens := make([]domain.User, 4), make([]domain.TokenHash, 4)
		for i := range users {
			_, users[i] = mustRegister(t, s)
			tokens[i] = mustChange(t, s, users[i].ID, newOne)
		}
		application, handle := mustApply(t, s, newOne), newHandle(t)
		passed := make([]bool, len(users)+1)
		atOnce(len(passed), func(i int) {
			if i < len(users) {
				result, err := s.ReplaceContact(ctx, users[i].ID, tokens[i])
				if err != nil || result != outport.ContactReplaced && result != outport.ContactTaken {
					t.Errorf("置き換えの結果が違う: %v %v", result, err)
				}
				passed[i] = result == outport.ContactReplaced
				return
			}
			result, err := s.CompleteRegistration(ctx, application, handle, domain.RestoreDisplayName("名前"), testSecret)
			if err != nil || result != outport.RegistrationCompleted && result != outport.RegistrationContactTaken {
				t.Errorf("登録の結果が違う: %v %v", result, err)
			}
			passed[i] = result == outport.RegistrationCompleted
		})
		wantOnePassed(t, passed)
	}
}

// AUTH-51: 確定していない、同じ連絡先の登録と、置き換えは、先の確定を待ち、使われていることになる。エラーにならない。
func TestSameContactWaits(t *testing.T) {
	s := openTestStore(t)
	t.Run("登録が先", func(t *testing.T) {
		contact, user := mustRegister(t, s)
		newOne, handle := newContact(t), newHandle(t)
		token := mustChange(t, s, user.ID, newOne)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			_, err := tx.Exec(ctx, insertUser, newOne.String(), handle.String(), "名前", testSecret.String())
			return err
		}, func() {
			if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactTaken {
				t.Errorf("結果が違う: %v %v", result, err)
			}
		})
		wantContact(t, s, user.ID, contact)
		if !changeExists(t, s, user.ID, token) {
			t.Error("申し込みが、除かれた")
		}
	})
	t.Run("置き換えが先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		newOne := newContact(t)
		token, application := mustChange(t, s, user.ID, newOne), mustApply(t, s, newOne)
		whileOpen(t, s, replacing(t, user.ID, token, newOne), func() {
			result, err := s.CompleteRegistration(ctx, application, domain.RestoreHandle("h_"+user.Handle.String()), domain.RestoreDisplayName("名前"), testSecret)
			if err != nil || result != outport.RegistrationContactTaken {
				t.Errorf("結果が違う: %v %v", result, err)
			}
		})
	})
}

// replacing は、連絡先を置き換える操作と、同じ文を、同じ順に行う関数を返す。
func replacing(t *testing.T, user domain.UserID, token domain.TokenHash, newContact domain.Contact) func(tx *sqldb.Tx) error {
	return func(tx *sqldb.Tx) error {
		if n, err := tx.Exec(ctx, deleteContactChange, string(user), token[:]); err != nil || n != 1 {
			t.Errorf("申し込みを除けない: %d %v", n, err)
		}
		if n, err := tx.Exec(ctx, updateContact, string(user), newContact.String()); err != nil || n != 1 {
			t.Errorf("連絡先を書き換えられない: %d %v", n, err)
		}
		_, err := tx.Exec(ctx, deleteResetApplicationOfUser, string(user))
		return err
	}
}

// AUTH-51、AUTH-34: 連絡先の置き換えと、再設定の申し込みの保管が重なっても、以前の連絡先へ送る資格は、残らない。
func TestReplaceContactAndSaveResetApplication(t *testing.T) {
	s := openTestStore(t)
	t.Run("置き換えが先", func(t *testing.T) {
		old, user := mustRegister(t, s)
		newOne, reset := newContact(t), newTokenHash(t)
		token := mustChange(t, s, user.ID, newOne)
		whileOpen(t, s, replacing(t, user.ID, token, newOne), func() {
			if saved, err := s.SaveResetApplication(ctx, user.ID, old, reset, farFuture); err != nil || saved {
				t.Errorf("以前の連絡先で、保管した: %v %v", saved, err)
			}
		})
		if resetExists(t, s, reset) {
			t.Error("以前の連絡先での申し込みが、残っている")
		}
	})
	t.Run("申し込みが先", func(t *testing.T) {
		old, user := mustRegister(t, s)
		newOne, reset := newContact(t), newTokenHash(t)
		token := mustChange(t, s, user.ID, newOne)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			n, err := tx.Exec(ctx, upsertResetApplication, string(user.ID), old.String(), reset[:], farFuture)
			if err != nil || n != 1 {
				t.Errorf("保管できない: %d %v", n, err)
			}
			return nil
		}, func() {
			if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactReplaced {
				t.Errorf("置き換わらない: %v %v", result, err)
			}
		})
		if resetExists(t, s, reset) {
			t.Error("以前の連絡先での申し込みが、残っている")
		}
	})
}

// AUTH-51、AUTH-34: 連絡先の置き換えと、再設定の完了が重なった結果は、いずれかの順に、1つずつ処理した結果と、一致する。
func TestReplaceContactAndCompleteReset(t *testing.T) {
	s := openTestStore(t)
	t.Run("置き換えが先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		newOne, reset := newContact(t), mustApplyReset(t, s, user.ID)
		token := mustChange(t, s, user.ID, newOne)
		whileOpen(t, s, replacing(t, user.ID, token, newOne), func() {
			if got, err := s.CompleteReset(ctx, reset, testSecret, otherSecret); err != nil || got.Result != outport.SecretTargetGone {
				t.Errorf("結果が違う: %v %v", got.Result, err)
			}
		})
		wantSecret(t, s, user.ID, testSecret)
		wantContact(t, s, user.ID, newOne)
	})
	t.Run("完了が先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		newOne, reset := newContact(t), mustApplyReset(t, s, user.ID)
		token := mustChange(t, s, user.ID, newOne)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			// 再設定の完了と、同じ文を、同じ順に行う。
			if n, err := tx.Exec(ctx, updateSecretByReset, reset[:], testSecret.String(), otherSecret.String()); err != nil || n != 1 {
				t.Errorf("秘密を書き換えられない: %d %v", n, err)
			}
			_, err := tx.Exec(ctx, deleteResetApplication, reset[:])
			return err
		}, func() {
			if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactReplaced {
				t.Errorf("置き換わらない: %v %v", result, err)
			}
		})
		wantSecret(t, s, user.ID, otherSecret)
		wantContact(t, s, user.ID, newOne)
	})
}

// AUTH-51: 実装した操作どうしを、揃えて始めても、デッドロックにならず、置き換えの後に、以前の連絡先での申し込みは、残らない。
func TestReplaceContactAndResetConcurrently(t *testing.T) {
	s := openTestStore(t)
	for range 20 {
		old, user := mustRegister(t, s)
		_, session := mustLogin(t, s, nil, user.ID, farFuture)
		newOne, reset := newContact(t), mustApplyReset(t, s, user.ID)
		token := mustChange(t, s, user.ID, newOne)
		again := []domain.TokenHash{newTokenHash(t), newTokenHash(t)}
		atOnce(5, func(i int) {
			var err error
			switch i {
			case 0:
				var result outport.ContactReplaceResult
				if result, err = s.ReplaceContact(ctx, user.ID, token); result != outport.ContactReplaced {
					t.Errorf("置き換わらない: %v", result)
				}
			case 1:
				_, err = s.CompleteReset(ctx, reset, testSecret, otherSecret)
			case 2:
				_, err = s.ChangeSecret(ctx, user.ID, session.ID, testSecret, thirdSecret)
			default:
				_, err = s.SaveResetApplication(ctx, user.ID, old, again[i-3], farFuture)
			}
			if err != nil {
				t.Error(err)
			}
		})
		for _, token := range append(again, reset) {
			if resetExists(t, s, token) {
				t.Fatal("以前の連絡先での申し込みが、残っている")
			}
		}
	}
}

// AUTH-49、AUTH-51: 連絡先の変更の申し込みの保管と、置き換えが重なっても、どちらも、エラーにならない。
func TestSaveContactChangeAndReplaceContact(t *testing.T) {
	s := openTestStore(t)
	t.Run("置き換えが先", func(t *testing.T) {
		_, user := mustRegister(t, s)
		newOne, again := newContact(t), newTokenHash(t)
		token, another := mustChange(t, s, user.ID, newOne), newContact(t)
		whileOpen(t, s, replacing(t, user.ID, token, newOne), func() {
			if err := s.SaveContactChange(ctx, user.ID, another, again, farFuture); err != nil {
				t.Error(err)
			}
		})
		wantContact(t, s, user.ID, newOne)
		if !changeExists(t, s, user.ID, again) {
			t.Error("後の申し込みが、ない")
		}
	})
	t.Run("申し込みが先", func(t *testing.T) {
		contact, user := mustRegister(t, s)
		token, again, another := mustChange(t, s, user.ID, newContact(t)), newTokenHash(t), newContact(t)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			_, err := tx.Exec(ctx, upsertContactChange, string(user.ID), again[:], another.String(), farFuture)
			return err
		}, func() {
			if result, err := s.ReplaceContact(ctx, user.ID, token); err != nil || result != outport.ContactChangeGone {
				t.Errorf("結果が違う: %v %v", result, err)
			}
		})
		wantContact(t, s, user.ID, contact)
	})
	t.Run("揃えて始める", func(t *testing.T) {
		for range 20 {
			_, user := mustRegister(t, s)
			token, another := mustChange(t, s, user.ID, newContact(t)), newContact(t)
			tokens := []domain.TokenHash{newTokenHash(t), newTokenHash(t), newTokenHash(t)}
			atOnce(len(tokens)+1, func(i int) {
				var err error
				if i == len(tokens) {
					_, err = s.ReplaceContact(ctx, user.ID, token)
				} else {
					err = s.SaveContactChange(ctx, user.ID, another, tokens[i], farFuture)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
	})
}

// AUTH-50: 期限が、渡した時刻以前の申し込みだけを、新しい連絡先とともに除く。引くことは、期限を比べない。
// 期限と、渡す時刻は、実際の時刻より前にする。並行に走る、ほかのテストの申し込みを、消さないためである。
func TestDeleteExpiredContactChanges(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	users := make([]domain.User, 3)
	tokens := make([]domain.TokenHash, 3)
	for i, expiresAt := range []time.Time{now.Add(-time.Hour), now, now.Add(time.Microsecond)} {
		_, users[i] = mustRegister(t, s)
		tokens[i] = newTokenHash(t)
		if err := s.SaveContactChange(ctx, users[i].ID, newContact(t), tokens[i], expiresAt); err != nil {
			t.Fatal(err)
		}
	}
	if !changeExists(t, s, users[0].ID, tokens[0]) {
		t.Error("期限を過ぎた、消す前の申し込みを、引けない")
	}
	if err := s.DeleteExpiredContactChanges(ctx, now); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{false, false, true} {
		if got := changeExists(t, s, users[i].ID, tokens[i]); got != want {
			t.Errorf("%d 番目の申し込みの有無が違う: %v", i, got)
		}
	}
}

// CMN-04: 処理の失敗のエラーの文面に、入力の値を含めない。
func TestContactErrorsDoNotContainInput(t *testing.T) {
	s := openTestStore(t)
	contact, handle, name, token := newContact(t), newHandle(t), domain.RestoreDisplayName("himitsu-name"), newTokenHash(t)
	user := domain.UserID(newUUID(t))
	// 居ない利用者の申し込みは、参照の制約に当たる。
	missing := s.SaveContactChange(ctx, user, contact, token, farFuture)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, _, updated := s.UpdateProfile(ctx, user, &handle, &name)
	_, _, found := s.FindContactChange(ctx, user, token)
	_, replaced := s.ReplaceContact(ctx, user, token)
	for i, err := range []error{
		missing, updated, found, replaced, s.SaveContactChange(ctx, user, contact, token, farFuture),
		s.DeleteContactChange(ctx, user), s.DeleteExpiredContactChanges(ctx, baseTime),
	} {
		if err == nil {
			t.Fatalf("%d 番目が、失敗しなかった", i)
		}
		for _, value := range []string{contact.String(), handle.String(), name.String(), string(user)} {
			if strings.Contains(err.Error(), value) {
				t.Errorf("%d 番目のエラーの文面が、入力の値を含む", i)
			}
		}
	}
}

// 連絡先の置き換えの途中で、別のプロセスが、保管先を開いても、デッドロックにならない(表を作る順。ADR-0014「帰結」)。
func TestOpenDuringReplaceContact(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	mustApplyReset(t, s, user.ID)
	newOne := newContact(t)
	token := mustChange(t, s, user.ID, newOne)
	done := make(chan error, 1)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		if n, err := tx.Exec(ctx, deleteContactChange, string(user.ID), token[:]); err != nil || n != 1 {
			t.Errorf("申し込みを除けない: %d %v", n, err)
		}
		if n, err := tx.Exec(ctx, updateContact, string(user.ID), newOne.String()); err != nil || n != 1 {
			t.Errorf("連絡先を書き換えられない: %d %v", n, err)
		}
		// 再設定の申し込みの表には、まだ触れていない。表を作る処理は、待たずに終わってもよい。
		go func() { done <- createTables(ctx, s.db) }()
		time.Sleep(200 * time.Millisecond)
		_, err := tx.Exec(ctx, deleteResetApplicationOfUser, string(user.ID))
		return err
	})
	if err != nil {
		t.Errorf("再設定の申し込みを除けない: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("表を作れない: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("表を作る処理が、終わらない")
	}
}
