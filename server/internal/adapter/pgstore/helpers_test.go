package pgstore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// テストは、テストのための PostgreSQL(compose.yaml の postgres-test)に対して実行する。
// 保管データは、消さない。テストごとに、実行ごとに異なる、利用者の識別子を使い、ほかのテストが書いた保管データに、依らない。
// 接続の指定がない場合は、飛ばさずに、失敗する。

var ctx = context.Background()

// openTestStore は、保管先を開く。
func openTestStore(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("CHAT_TEST_PG_URL")
	file := os.Getenv("CHAT_TEST_PG_PASSWORD_FILE")
	if url == "" || file == "" {
		t.Fatal("CHAT_TEST_PG_URL と、CHAT_TEST_PG_PASSWORD_FILE が、指定されていない。make server-test で実行する")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("パスワードのファイルを、読めない: %v", err)
	}
	s, err := Open(ctx, url, strings.TrimRight(string(raw), "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// randomHex は、乱数から作った、n バイトの、16進の文字列を返す。
func randomHex(t *testing.T, n int) string {
	t.Helper()
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(buf)
}

// newUser は、実行ごとに異なる、利用者の識別子を返す。
func newUser(t *testing.T, name string) domain.UserID {
	t.Helper()
	return domain.UserID(name + "-" + randomHex(t, 8))
}

// newPair は、実行ごとに異なる2人と、その組を返す。
func newPair(t *testing.T) (a, b domain.UserID, pair domain.Pair) {
	t.Helper()
	a, b = newUser(t, "a"), newUser(t, "b")
	return a, b, mustPair(t, a, b)
}

func mustPair(t *testing.T, a, b domain.UserID) domain.Pair {
	t.Helper()
	pair, err := domain.NewPair(a, b)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

// newUUID は、乱数から作った、UUID の文字列の形の値を返す。
func newUUID(t *testing.T) string {
	t.Helper()
	h := randomHex(t, 16)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func newSendID(t *testing.T) domain.SendID {
	t.Helper()
	id, err := domain.ParseSendID(newUUID(t))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func mustBody(t *testing.T, raw string) domain.Body {
	t.Helper()
	body, err := domain.NewBody(raw)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// baseTime は、テストで使う、送信の日時の基準。
var baseTime = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

// newDraft は、新しい送信の識別子を持つ、保管する前のメッセージを返す。
func newDraft(t *testing.T, sender domain.UserID, body string) domain.Draft {
	t.Helper()
	return domain.Draft{Sender: sender, SendID: newSendID(t), Body: mustBody(t, body), SentAt: baseTime}
}

// mustSave は、新たに保管できることを確かめて、保管したメッセージを返す。
func mustSave(t *testing.T, s *Store, pair domain.Pair, draft domain.Draft) domain.Message {
	t.Helper()
	msg, created, err := s.Save(ctx, pair, draft)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("新たに保管したことに、なっていない")
	}
	return msg
}

// mustHistory は、履歴を引く。
func mustHistory(t *testing.T, s *Store, id domain.ConversationID, before *domain.Position, limit int) (msgs []domain.Message, more, anchorFound bool) {
	t.Helper()
	msgs, more, anchorFound, err := s.History(ctx, id, before, limit)
	if err != nil {
		t.Fatal(err)
	}
	return msgs, more, anchorFound
}

// wantPositions は、メッセージの順序が、from から、1ずつ増えていることを確かめる。
func wantPositions(t *testing.T, msgs []domain.Message, from, count int) {
	t.Helper()
	if len(msgs) != count {
		t.Fatalf("メッセージの数が違う: got %d, want %d", len(msgs), count)
	}
	for i, msg := range msgs {
		if want := domain.Position(from + i); msg.Position != want {
			t.Fatalf("%d 番目の順序が違う: got %d, want %d", i, msg.Position, want)
		}
	}
}
