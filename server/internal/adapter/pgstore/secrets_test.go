package pgstore

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/pgstore/sqldb"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
	"github.com/AkinoriS83/ca-chat-app/server/internal/outport"
)

// 出力ポート Accounts のうち、再設定の申し込みと、秘密を置き換える操作の約束を確かめる(ADR-0001「決定」)。

// mustApplyReset は、再設定の申し込みを保管して、その資格の計算した値を返す。
func mustApplyReset(t *testing.T, s *Store, user domain.UserID) domain.TokenHash {
	t.Helper()
	token := newTokenHash(t)
	if saved, err := s.SaveResetApplication(ctx, user, contactOf(t, s, user), token, farFuture); err != nil || !saved {
		t.Fatalf("再設定の申し込みを保管できない: %v %v", saved, err)
	}
	return token
}

// contactOf は、利用者の、保管されている連絡先を返す。
func contactOf(t *testing.T, s *Store, user domain.UserID) domain.Contact {
	t.Helper()
	var contact string
	if found, err := s.db.QueryRow(ctx, `SELECT contact FROM users WHERE id = $1`, string(user)).Scan(&contact); err != nil || !found {
		t.Fatalf("利用者の連絡先を引けない: %v %v", found, err)
	}
	return domain.RestoreContact(contact)
}

func resetExists(t *testing.T, s *Store, token domain.TokenHash) bool {
	t.Helper()
	_, _, found, err := s.FindResetApplication(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func wantSecret(t *testing.T, s *Store, user domain.UserID, want domain.StoredSecret) {
	t.Helper()
	got, found, err := s.FindSecretByID(ctx, user)
	if err != nil || !found || got != want {
		t.Errorf("保管した秘密が違う: %q %v %v, want %q", got, found, err, want)
	}
}

// wantRemoved は、除いたログイン状態が、順を問わず、want であることを確かめる。
func wantRemoved(t *testing.T, got []domain.SessionID, want ...domain.Session) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("除いたログイン状態の数が違う: %v", got)
	}
	for _, session := range want {
		if !slices.Contains(got, session.ID) {
			t.Errorf("除いたログイン状態に、%v がない: %v", session.ID, got)
		}
	}
}

// AUTH-28: 申し込みと、利用者の連絡先、保管した秘密を、資格から引ける。
// 同じ利用者の申し込みは、置き換わり、以前の資格は、使えなくなる。別の利用者の申し込みは、変わらない。
func TestSaveResetApplication(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	other := mustApplyReset(t, s, another.ID)
	first := mustApplyReset(t, s, user.ID)

	reset, secret, found, err := s.FindResetApplication(ctx, first)
	want := domain.ResetApplication{User: user.ID, Contact: contact, ExpiresAt: farFuture}
	if err != nil || !found || reset != want || secret != testSecret {
		t.Errorf("引いた申し込みが違う: %+v %v %v", reset, found, err)
	}
	second := mustApplyReset(t, s, user.ID)
	if resetExists(t, s, first) || !resetExists(t, s, second) || !resetExists(t, s, other) {
		t.Error("再びの申し込みの後の、申し込みの有無が違う")
	}
	wantSecret(t, s, user.ID, testSecret)

	if _, found, err := s.FindSecretByID(ctx, domain.UserID(newUUID(t))); err != nil || found {
		t.Errorf("居ない利用者の秘密の結果が違う: %v %v", found, err)
	}
}

// AUTH-51: 利用者の連絡先と、一致しない場合は、保管しない。以前の申し込みも、変わらない。
func TestSaveResetApplicationContactMismatch(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	other, _ := mustRegister(t, s)
	first := mustApplyReset(t, s, user.ID)
	for _, contact := range []domain.Contact{newContact(t), other} {
		token := newTokenHash(t)
		if saved, err := s.SaveResetApplication(ctx, user.ID, contact, token, farFuture); err != nil || saved {
			t.Errorf("一致しない連絡先で、保管した: %v %v", saved, err)
		}
		if resetExists(t, s, token) || !resetExists(t, s, first) {
			t.Error("申し込みの有無が違う")
		}
	}
}

// AUTH-28: 同じ利用者の、同時の保管でも、申し込みは、1つである。
func TestSaveResetApplicationConcurrently(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	tokens := make([]domain.TokenHash, 8)
	for i := range tokens {
		tokens[i] = newTokenHash(t)
	}
	atOnce(len(tokens), func(i int) {
		if saved, err := s.SaveResetApplication(ctx, user.ID, contact, tokens[i], farFuture); err != nil || !saved {
			t.Errorf("保管できない: %v %v", saved, err)
		}
	})
	remaining := 0
	for _, token := range tokens {
		if resetExists(t, s, token) {
			remaining++
		}
	}
	if remaining != 1 {
		t.Errorf("申し込みの数が違う: %d", remaining)
	}
}

// AUTH-30: 申し込みを除き、秘密を置き換え、その利用者の、すべてのログイン状態を除く。ほかの利用者は、変わらない。
func TestCompleteReset(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	token1, session1 := mustLogin(t, s, nil, user.ID, farFuture)
	token2, session2 := mustLogin(t, s, nil, user.ID, farFuture)
	otherToken, _ := mustLogin(t, s, nil, another.ID, farFuture)
	reset, otherReset := mustApplyReset(t, s, user.ID), mustApplyReset(t, s, another.ID)

	got, err := s.CompleteReset(ctx, reset, testSecret, otherSecret)
	if err != nil || got.Result != outport.SecretReplaced {
		t.Fatalf("置き換わらない: %+v %v", got, err)
	}
	wantRemoved(t, got.Removed, session1, session2)
	wantSecret(t, s, user.ID, otherSecret)
	if resetExists(t, s, reset) || sessionExists(t, s, token1) || sessionExists(t, s, token2) {
		t.Error("申し込みか、ログイン状態が、残っている")
	}
	wantSecret(t, s, another.ID, testSecret)
	if !resetExists(t, s, otherReset) || !sessionExists(t, s, otherToken) {
		t.Error("別の利用者の、申し込みか、ログイン状態が、除かれた")
	}
	// 同じ資格では、もう1度は、置き換えない。
	if got, err := s.CompleteReset(ctx, reset, otherSecret, thirdSecret); err != nil || got.Result != outport.SecretTargetGone || got.Removed != nil {
		t.Errorf("使用済みの資格の結果が違う: %+v %v", got, err)
	}
	wantSecret(t, s, user.ID, otherSecret)
}

// AUTH-36: 秘密を置き換え、keep を除く、その利用者の、すべてのログイン状態を除く。keep は、資格も、期限も、変わらない。
func TestChangeSecret(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	keepToken, keep := mustLogin(t, s, nil, user.ID, farFuture)
	token, session := mustLogin(t, s, nil, user.ID, farFuture)
	otherToken, _ := mustLogin(t, s, nil, another.ID, farFuture)
	reset := mustApplyReset(t, s, user.ID)

	got, err := s.ChangeSecret(ctx, user.ID, keep.ID, testSecret, otherSecret)
	if err != nil || got.Result != outport.SecretReplaced {
		t.Fatalf("置き換わらない: %+v %v", got, err)
	}
	wantRemoved(t, got.Removed, session)
	wantSecret(t, s, user.ID, otherSecret)
	wantSecret(t, s, another.ID, testSecret)
	if kept, found, err := s.FindSession(ctx, keepToken); err != nil || !found || kept != keep {
		t.Errorf("操作した端末のログイン状態が、変わった: %+v %v %v", kept, found, err)
	}
	if sessionExists(t, s, token) || !sessionExists(t, s, otherToken) {
		t.Error("除いたログイン状態が違う")
	}
	// 再設定の申し込みは、変わらない。
	if !resetExists(t, s, reset) {
		t.Error("再設定の申し込みが、除かれた")
	}
	// ほかのログイン状態が、ない場合。
	if got, err := s.ChangeSecret(ctx, user.ID, keep.ID, otherSecret, thirdSecret); err != nil || got.Result != outport.SecretReplaced || len(got.Removed) != 0 {
		t.Errorf("結果が違う: %+v %v", got, err)
	}
}

// AUTH-30、AUTH-36、AUTH-40: 置き換えなかった場合は、秘密も、ログイン状態も、申し込みも、変わらない。
func TestSecretNotReplaced(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	token, session := mustLogin(t, s, nil, user.ID, farFuture)
	_, foreign := mustLogin(t, s, nil, another.ID, farFuture)
	_, gone := mustLogin(t, s, nil, user.ID, farFuture)
	if err := s.DeleteSession(ctx, gone.ID); err != nil {
		t.Fatal(err)
	}
	reset := mustApplyReset(t, s, user.ID)

	change := func(keep domain.SessionID, expected domain.StoredSecret) func() (outport.SecretReplacement, error) {
		return func() (outport.SecretReplacement, error) {
			return s.ChangeSecret(ctx, user.ID, keep, expected, thirdSecret)
		}
	}
	for name, tt := range map[string]struct {
		run  func() (outport.SecretReplacement, error)
		want outport.SecretReplaceResult
	}{
		"再設定、申し込みがない": {func() (outport.SecretReplacement, error) {
			return s.CompleteReset(ctx, newTokenHash(t), testSecret, thirdSecret)
		}, outport.SecretTargetGone},
		"再設定、秘密が一致しない": {func() (outport.SecretReplacement, error) {
			return s.CompleteReset(ctx, reset, otherSecret, thirdSecret)
		}, outport.SecretStale},
		"変更、秘密が一致しない":        {change(session.ID, otherSecret), outport.SecretStale},
		"変更、ログイン状態がない":       {change(gone.ID, testSecret), outport.SecretTargetGone},
		"変更、別の利用者のログイン状態である": {change(foreign.ID, testSecret), outport.SecretTargetGone},
		"変更、両方に当たる":          {change(gone.ID, otherSecret), outport.SecretStale},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := tt.run()
			if err != nil || got.Result != tt.want || got.Removed != nil {
				t.Errorf("結果が違う: %+v %v, want %v", got, err, tt.want)
			}
			wantSecret(t, s, user.ID, testSecret)
			if !sessionExists(t, s, token) || !resetExists(t, s, reset) {
				t.Error("置き換えなかったのに、ログイン状態か、申し込みが、除かれた")
			}
		})
	}
}

// AUTH-40: 同じ資格による、同時の要求のうち、秘密を置き換えるのは、1つである。ほかは、申し込みがないことになる。
func TestCompleteResetConcurrently(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	mustLogin(t, s, nil, user.ID, farFuture)
	reset := mustApplyReset(t, s, user.ID)
	wantOneReplaced(t, s, user.ID, outport.SecretTargetGone, func(replacement domain.StoredSecret) (outport.SecretReplacement, error) {
		return s.CompleteReset(ctx, reset, testSecret, replacement)
	})
}

// AUTH-40: 同じ秘密で確かめた、同時の変更のうち、置き換えるのは、1つである。ほかは、秘密が変わっていたことになる。
func TestChangeSecretConcurrently(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, keep := mustLogin(t, s, nil, user.ID, farFuture)
	wantOneReplaced(t, s, user.ID, outport.SecretStale, func(replacement domain.StoredSecret) (outport.SecretReplacement, error) {
		return s.ChangeSecret(ctx, user.ID, keep.ID, testSecret, replacement)
	})
}

// wantOneReplaced は、replace を、異なる値で、同時に呼び、1つだけが置き換え、ほかが、すべて rest であることを確かめる。
func wantOneReplaced(t *testing.T, s *Store, user domain.UserID, rest outport.SecretReplaceResult, replace func(replacement domain.StoredSecret) (outport.SecretReplacement, error)) {
	t.Helper()
	const n = 8
	value := func(i int) domain.StoredSecret {
		return domain.RestoreStoredSecret("$test$同時の値" + strconv.Itoa(i))
	}
	results := make([]outport.SecretReplacement, n)
	atOnce(n, func(i int) {
		var err error
		if results[i], err = replace(value(i)); err != nil {
			t.Error(err)
		}
	})
	replaced := -1
	for i, got := range results {
		switch {
		case got.Result == outport.SecretReplaced && replaced < 0:
			replaced = i
		case got.Result != rest:
			t.Errorf("%d 番目の結果が違う: %+v", i, got)
		}
	}
	if replaced < 0 {
		t.Fatal("どの要求も、置き換えていない")
	}
	wantSecret(t, s, user, value(replaced))
}

// whileOpen は、first を、トランザクションの中で行い、開いたままにして、second を始める。second が待つことを確かめてから、
// 先のものを確定し、second が終わるのを待つ。
func whileOpen(t *testing.T, s *Store, first func(tx *sqldb.Tx) error, second func()) {
	t.Helper()
	done := make(chan struct{})
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		if err := first(tx); err != nil {
			return err
		}
		go func() {
			defer close(done)
			second()
		}()
		select {
		case <-done:
			t.Error("後の操作が、先のものを、待たなかった")
		case <-time.After(200 * time.Millisecond):
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("後の操作が、終わらない")
	}
}

// AUTH-40: 秘密の置き換えと、ログインが重なっても、以前の秘密で確かめたログイン状態は、残らない。
// 置き換えが先であれば、ログインは、確定を待ち、ログイン状態を作らない。ログインが先であれば、置き換えは、確定を待ち、
// 作られたログイン状態を除く。
func TestReplacementAndLogin(t *testing.T) {
	t.Run("置き換えが先", func(t *testing.T) {
		s := openTestStore(t)
		_, user := mustRegister(t, s)
		oldToken, old := mustLogin(t, s, nil, user.ID, farFuture)
		token := newTokenHash(t)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			// 置き換える操作の、利用者の行への書き込みまでを、行ったところで、止める。文は、再設定と、変更で、同じである。
			n, err := tx.Exec(ctx, updateSecret, string(user.ID), testSecret.String(), otherSecret.String())
			if err != nil || n != 1 {
				t.Errorf("書き換えられない: %d %v", n, err)
			}
			return nil
		}, func() {
			if _, created, err := s.ReplaceSession(ctx, &old.ID, token, user.ID, testSecret, farFuture); err != nil || created {
				t.Errorf("以前の秘密で確かめたログイン状態を、作った: %v %v", created, err)
			}
		})
		if sessionExists(t, s, token) || !sessionExists(t, s, oldToken) {
			t.Error("作れなかったログインが、ログイン状態を変えた")
		}
	})
	replacements := map[string]func(s *Store, user domain.UserID, keep domain.SessionID, reset domain.TokenHash) (outport.SecretReplacement, error){
		"再設定": func(s *Store, _ domain.UserID, _ domain.SessionID, reset domain.TokenHash) (outport.SecretReplacement, error) {
			return s.CompleteReset(ctx, reset, testSecret, otherSecret)
		},
		"変更": func(s *Store, user domain.UserID, keep domain.SessionID, _ domain.TokenHash) (outport.SecretReplacement, error) {
			return s.ChangeSecret(ctx, user, keep, testSecret, otherSecret)
		},
	}
	for name, replace := range replacements {
		t.Run("ログインが先、"+name+"が後", func(t *testing.T) {
			s := openTestStore(t)
			_, user := mustRegister(t, s)
			keepToken, keep := mustLogin(t, s, nil, user.ID, farFuture)
			reset := mustApplyReset(t, s, user.ID)
			token := newTokenHash(t)
			whileOpen(t, s, func(tx *sqldb.Tx) error {
				// ログイン状態を作る操作と、同じ文を、同じ順に行う。
				var one int
				if found, err := tx.QueryRow(ctx, lockUserWithSecret, string(user.ID), testSecret.String()).Scan(&one); err != nil || !found {
					t.Errorf("利用者を確かめられない: %v %v", found, err)
				}
				_, err := tx.Exec(ctx, insertSession, token[:], string(user.ID), farFuture)
				return err
			}, func() {
				got, err := replace(s, user.ID, keep.ID, reset)
				if err != nil || got.Result != outport.SecretReplaced {
					t.Errorf("置き換わらない: %+v %v", got, err)
				}
			})
			if sessionExists(t, s, token) {
				t.Error("以前の秘密で確かめたログイン状態が、残っている")
			}
			if got, want := sessionExists(t, s, keepToken), name == "変更"; got != want {
				t.Errorf("操作した端末のログイン状態の有無が違う: %v", got)
			}
		})
	}
}

// AUTH-40: 実装した操作どうしを、揃えて始めても、デッドロックにならず、以前の秘密で確かめたログイン状態は、残らない。
func TestReplacementAndLoginConcurrently(t *testing.T) {
	s := openTestStore(t)
	for range 20 {
		_, user := mustRegister(t, s)
		_, device := mustLogin(t, s, nil, user.ID, farFuture)
		_, old := mustLogin(t, s, nil, user.ID, farFuture)
		reset := mustApplyReset(t, s, user.ID)
		tokens := []domain.TokenHash{newTokenHash(t), newTokenHash(t), newTokenHash(t)}
		var changed, completed outport.SecretReplacement
		atOnce(len(tokens)+2, func(i int) {
			var err error
			switch i {
			case 0:
				changed, err = s.ChangeSecret(ctx, user.ID, device.ID, testSecret, otherSecret)
			case 1:
				completed, err = s.CompleteReset(ctx, reset, testSecret, thirdSecret)
			default:
				_, _, err = s.ReplaceSession(ctx, &old.ID, tokens[i-2], user.ID, testSecret, farFuture)
			}
			if err != nil {
				t.Error(err)
			}
		})
		if (changed.Result == outport.SecretReplaced) == (completed.Result == outport.SecretReplaced) {
			t.Fatalf("置き換えたのが、1つでない: %+v %+v", changed, completed)
		}
		for _, token := range tokens {
			if sessionExists(t, s, token) {
				t.Fatal("以前の秘密で確かめたログイン状態が、残っている")
			}
		}
	}
}

// AUTH-40、AUTH-03: 同じ端末でのログインが、先に確定した後の変更は、操作した端末のログイン状態がないことになり、置き換えない。
func TestChangeSecretAfterLoginOnSameDevice(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, device := mustLogin(t, s, nil, user.ID, farFuture)
	token := newTokenHash(t)
	whileOpen(t, s, func(tx *sqldb.Tx) error {
		var one int
		if found, err := tx.QueryRow(ctx, lockUserWithSecret, string(user.ID), testSecret.String()).Scan(&one); err != nil || !found {
			t.Errorf("利用者を確かめられない: %v %v", found, err)
		}
		if _, err := tx.Exec(ctx, deleteSession, device.ID.String()); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, insertSession, token[:], string(user.ID), farFuture)
		return err
	}, func() {
		got, err := s.ChangeSecret(ctx, user.ID, device.ID, testSecret, otherSecret)
		if err != nil || got.Result != outport.SecretTargetGone {
			t.Errorf("結果が違う: %+v %v", got, err)
		}
	})
	wantSecret(t, s, user.ID, testSecret)
	if !sessionExists(t, s, token) {
		t.Error("新しいログイン状態が、除かれた")
	}
}

// 同じ利用者のログインどうしは、待たない。
func TestLoginsDoNotWaitForEachOther(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		var one int
		if found, err := tx.QueryRow(ctx, lockUserWithSecret, string(user.ID), testSecret.String()).Scan(&one); err != nil || !found {
			t.Errorf("利用者を確かめられない: %v %v", found, err)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			if _, created, err := s.ReplaceSession(ctx, nil, newTokenHash(t), user.ID, testSecret, farFuture); err != nil || !created {
				t.Errorf("ログイン状態を作れない: %v %v", created, err)
			}
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("先のログインを、待っている")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// AUTH-28、AUTH-40: 再設定の完了と、同じ利用者の、再びの申し込みが重なっても、どちらも、エラーにならない。
func TestCompleteResetAndSaveResetApplication(t *testing.T) {
	s := openTestStore(t)
	t.Run("完了が先", func(t *testing.T) {
		contact, user := mustRegister(t, s)
		reset, again := mustApplyReset(t, s, user.ID), newTokenHash(t)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			if n, err := tx.Exec(ctx, deleteResetApplication, reset[:]); err != nil || n != 1 {
				t.Errorf("申し込みを除けない: %d %v", n, err)
			}
			_, err := tx.Exec(ctx, updateSecret, string(user.ID), testSecret.String(), otherSecret.String())
			return err
		}, func() {
			if saved, err := s.SaveResetApplication(ctx, user.ID, contact, again, farFuture); err != nil || !saved {
				t.Errorf("保管できない: %v %v", saved, err)
			}
		})
		if resetExists(t, s, reset) || !resetExists(t, s, again) {
			t.Error("申し込みの有無が違う")
		}
	})
	t.Run("申し込みが先", func(t *testing.T) {
		contact, user := mustRegister(t, s)
		reset, again := mustApplyReset(t, s, user.ID), newTokenHash(t)
		whileOpen(t, s, func(tx *sqldb.Tx) error {
			_, err := tx.Exec(ctx, upsertResetApplication, string(user.ID), contact.String(), again[:], farFuture)
			return err
		}, func() {
			got, err := s.CompleteReset(ctx, reset, testSecret, otherSecret)
			if err != nil || got.Result != outport.SecretTargetGone {
				t.Errorf("結果が違う: %+v %v", got, err)
			}
		})
		wantSecret(t, s, user.ID, testSecret)
		if !resetExists(t, s, again) {
			t.Error("後の申し込みが、ない")
		}
	})
	t.Run("揃えて始める", func(t *testing.T) {
		for range 20 {
			contact, user := mustRegister(t, s)
			reset := mustApplyReset(t, s, user.ID)
			tokens := []domain.TokenHash{newTokenHash(t), newTokenHash(t), newTokenHash(t)}
			atOnce(len(tokens)+1, func(i int) {
				var err error
				if i == len(tokens) {
					_, err = s.CompleteReset(ctx, reset, testSecret, otherSecret)
				} else {
					_, err = s.SaveResetApplication(ctx, user.ID, contact, tokens[i], farFuture)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
	})
}

// AUTH-29: 期限が、渡した時刻以前の申し込みだけを除く。引くことは、期限を比べない。
// 期限と、渡す時刻は、実際の時刻より前にする。並行に走る、ほかのテストの申し込みを、消さないためである。
func TestDeleteExpiredResetApplications(t *testing.T) {
	s := openTestStore(t)
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	save := func(expiresAt time.Time) domain.TokenHash {
		contact, user := mustRegister(t, s)
		token := newTokenHash(t)
		if saved, err := s.SaveResetApplication(ctx, user.ID, contact, token, expiresAt); err != nil || !saved {
			t.Fatalf("保管できない: %v %v", saved, err)
		}
		return token
	}
	before, at, after := save(now.Add(-time.Hour)), save(now), save(now.Add(time.Microsecond))
	if !resetExists(t, s, before) {
		t.Error("期限を過ぎた、消す前の申し込みを、引けない")
	}
	if err := s.DeleteExpiredResetApplications(ctx, now); err != nil {
		t.Fatal(err)
	}
	if resetExists(t, s, before) || resetExists(t, s, at) {
		t.Error("期限を過ぎた申し込みが、残っている")
	}
	if !resetExists(t, s, after) {
		t.Error("期限より前の申し込みが、除かれた")
	}
}

// CMN-04: 処理の失敗のエラーの文面に、保管する値を含めない。
func TestSecretErrorsDoNotContainInput(t *testing.T) {
	s := openTestStore(t)
	contact, user := mustRegister(t, s)
	_, session := mustLogin(t, s, nil, user.ID, farFuture)
	token := newTokenHash(t)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	_, completed := s.CompleteReset(ctx, token, testSecret, otherSecret)
	_, changed := s.ChangeSecret(ctx, user.ID, session.ID, testSecret, otherSecret)
	_, _, _, found := s.FindResetApplication(ctx, token)
	_, _, secret := s.FindSecretByID(ctx, user.ID)
	_, _, replaced := s.ReplaceSession(ctx, nil, token, user.ID, testSecret, farFuture)
	_, saved := s.SaveResetApplication(ctx, user.ID, contact, token, farFuture)
	purged := s.DeleteExpiredResetApplications(ctx, baseTime)
	for i, err := range []error{completed, changed, found, secret, replaced, saved, purged} {
		if err == nil {
			t.Fatalf("%d 番目が、失敗しなかった", i)
		}
		if strings.Contains(err.Error(), testSecret.String()) || strings.Contains(err.Error(), otherSecret.String()) || strings.Contains(err.Error(), contact.String()) {
			t.Errorf("エラーの文面が、保管する値を含む: %q", err.Error())
		}
	}
}

// 再設定の完了の途中で、別のプロセスが、保管先を開いても、デッドロックにならない。
// 索引を作る文は、既にある場合も、表の排他を取るため、表を作る順を、書き込みの順と揃えている。
func TestOpenDuringCompleteReset(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	mustLogin(t, s, nil, user.ID, farFuture)
	reset := mustApplyReset(t, s, user.ID)
	done := make(chan error, 1)
	err := s.db.InTx(ctx, func(tx *sqldb.Tx) error {
		if n, err := tx.Exec(ctx, deleteResetApplication, reset[:]); err != nil || n != 1 {
			t.Errorf("申し込みを除けない: %d %v", n, err)
		}
		go func() { done <- createTables(ctx, s.db) }()
		select {
		case err := <-done:
			t.Errorf("表を作る処理が、待たなかった: %v", err)
			done <- err
		case <-time.After(200 * time.Millisecond):
		}
		_, err := tx.Exec(ctx, deleteSessionsOfUser, string(user.ID))
		return err
	})
	if err != nil {
		t.Errorf("ログイン状態を除けない: %v", err)
	}
	if err := <-done; err != nil {
		t.Errorf("表を作れない: %v", err)
	}
}
