package pgstore

import (
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 出力ポート Sessions の、操作の約束を確かめる(ADR-0001「決定」)。

// mustLogin は、ログイン状態を作って、資格の計算した値とともに返す。
func mustLogin(t *testing.T, s *Store, old *domain.SessionID, user domain.UserID, expiresAt time.Time) (domain.TokenHash, domain.Session) {
	t.Helper()
	token := newTokenHash(t)
	session, created, err := s.ReplaceSession(ctx, old, token, user, testSecret, expiresAt)
	if err != nil || !created {
		t.Fatalf("ログイン状態を作れない: %v %v", created, err)
	}
	return token, session
}

func sessionExists(t *testing.T, s *Store, token domain.TokenHash) bool {
	t.Helper()
	_, found, err := s.FindSession(ctx, token)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// AUTH-19: ログイン状態を作り、資格の計算した値から引ける。
func TestReplaceSessionCreates(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	token, session := mustLogin(t, s, nil, user.ID, farFuture)
	if session.ID.String() == "" || session.User != user.ID || !session.ExpiresAt.Equal(farFuture) || session.ExpiresAt.Location() != time.UTC {
		t.Errorf("作ったログイン状態が違う: %+v", session)
	}
	got, found, err := s.FindSession(ctx, token)
	if err != nil || !found || got != session {
		t.Errorf("引いたログイン状態が違う: %+v %v %v", got, found, err)
	}
	if sessionExists(t, s, newTokenHash(t)) {
		t.Error("ないログイン状態が、見つかった")
	}
}

// AUTH-23: 以前のログイン状態だけを除く。同じ利用者の、別のログイン状態は、変わらない。別の利用者にも、替えられる。
func TestReplaceSessionReplaces(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	_, another := mustRegister(t, s)
	otherDevice, _ := mustLogin(t, s, nil, user.ID, farFuture)
	oldToken, old := mustLogin(t, s, nil, user.ID, farFuture)

	newToken, replaced := mustLogin(t, s, &old.ID, another.ID, farFuture)
	if replaced.ID == old.ID || replaced.User != another.ID {
		t.Errorf("新しいログイン状態が違う: %+v", replaced)
	}
	if sessionExists(t, s, oldToken) {
		t.Error("以前のログイン状態が、残っている")
	}
	if !sessionExists(t, s, newToken) || !sessionExists(t, s, otherDevice) {
		t.Error("残るはずのログイン状態が、ない")
	}

	// 以前のログイン状態が、既にない場合も、作る。
	if token, _ := mustLogin(t, s, &old.ID, user.ID, farFuture); !sessionExists(t, s, token) {
		t.Error("以前のものが、既にない場合に、作られない")
	}
}

// AUTH-23、AUTH-40: 秘密が一致しない場合と、居ない利用者の場合は、作らず、以前のログイン状態を、除かない。失敗した場合も、同じである。
func TestReplaceSessionKeepsOldOnFailure(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	token, old := mustLogin(t, s, nil, user.ID, farFuture)
	for name, tt := range map[string]struct {
		user      domain.UserID
		expected  domain.StoredSecret
		expiresAt time.Time
		failed    bool
	}{
		"秘密が一致しない": {user.ID, otherSecret, farFuture, false},
		"利用者が居ない":  {domain.UserID(newUUID(t)), testSecret, farFuture, false},
		"保管できない期限": {user.ID, testSecret, time.Date(300000, 1, 1, 0, 0, 0, 0, time.UTC), true},
	} {
		created := newTokenHash(t)
		got, ok, err := s.ReplaceSession(ctx, &old.ID, created, tt.user, tt.expected, tt.expiresAt)
		if ok || (err != nil) != tt.failed || got != (domain.Session{}) {
			t.Errorf("%s: 結果が違う: %+v %v %v", name, got, ok, err)
		}
		if !sessionExists(t, s, token) || sessionExists(t, s, created) {
			t.Errorf("%s: ログイン状態が、変わった", name)
		}
	}
}

// AUTH-25: そのログイン状態だけを除く。既にない場合も、エラーにしない。
func TestDeleteSession(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	token, session := mustLogin(t, s, nil, user.ID, farFuture)
	other, _ := mustLogin(t, s, nil, user.ID, farFuture)
	for range 2 {
		if err := s.DeleteSession(ctx, session.ID); err != nil {
			t.Fatal(err)
		}
	}
	if sessionExists(t, s, token) {
		t.Error("除いたログイン状態が、残っている")
	}
	if !sessionExists(t, s, other) {
		t.Error("別のログイン状態が、除かれた")
	}
}

// AUTH-24: 期限が、渡した時刻以前のログイン状態だけを除く。引くことは、期限を比べない。
// 期限と、渡す時刻は、実際の時刻より前にする。並行に走る、ほかのテストのログイン状態を、消さないためである。
func TestDeleteExpiredSessions(t *testing.T) {
	s := openTestStore(t)
	_, user := mustRegister(t, s)
	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	before, _ := mustLogin(t, s, nil, user.ID, now.Add(-time.Hour))
	at, _ := mustLogin(t, s, nil, user.ID, now)
	after, _ := mustLogin(t, s, nil, user.ID, now.Add(time.Microsecond))
	if !sessionExists(t, s, before) {
		t.Error("期限を過ぎた、消す前のログイン状態を、引けない")
	}
	if err := s.DeleteExpiredSessions(ctx, now); err != nil {
		t.Fatal(err)
	}
	if sessionExists(t, s, before) || sessionExists(t, s, at) {
		t.Error("期限を過ぎたログイン状態が、残っている")
	}
	if !sessionExists(t, s, after) {
		t.Error("期限より前のログイン状態が、除かれた")
	}
}
