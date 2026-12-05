package postgres

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres/sqlcgen"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// ADR-041: 識別子で、利用者を探す。連絡先は、含めない。
func TestUsers_FindByID(t *testing.T) {
	store, _ := newTestStoreWithUsers(t)
	ctx := context.Background()

	user, found, err := store.FindByID(ctx, userB)
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if user.ID != userB || user.Handle.String() != "userb" || user.DisplayName.String() != "userb" || user.ProfileRevision != 1 {
		t.Fatalf("利用者が違う: %+v", user)
	}

	if _, found, err := store.FindByID(ctx, "00000000-0000-4000-8000-0000000000ff"); err != nil || found {
		t.Fatalf("居ない利用者: found = %v, err = %v", found, err)
	}
	// UUID でない識別子は、保管した値から作られないため、完了できなかったものとする。
	var opErr *OpError
	if _, _, err := store.FindByID(ctx, "not-a-uuid"); !errors.As(err, &opErr) || opErr.Op != "find user by id" {
		t.Fatalf("OpError でない: %#v", err)
	}
}

// PS-07、PS-08、ADR-041、ADR-048: 成立した会話の相手の、すべてを、その会話の識別子とともに返す。どちらの側の項目に
// 居ても、返す。成立していない会話(メッセージのない行)の相手は、含めない。
func TestListDirectPeers(t *testing.T) {
	store, pool := newTestStoreWithUsers(t)
	ctx := context.Background()

	// userA と userB の会話は、成立している。userA と userC の会話は、行だけがある。
	first, err := appendOne(ctx, store, mustPair(t, userA, userB), userA, sendID1, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO conversations (user_low, user_high) VALUES ($1, $2)", string(userA), string(userC)); err != nil {
		t.Fatal(err)
	}

	handlesOf := func(user domain.UserID) []string {
		t.Helper()
		peers, err := store.ListDirectPeers(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		var handles []string
		for _, p := range peers {
			handles = append(handles, p.User.Handle.String())
			// 会話の識別子は、その2人の会話のものである。
			pair := mustPair(t, user, p.User.ID)
			conv, found, err := store.FindDirect(ctx, pair)
			if err != nil || !found || conv.ID != p.Conversation {
				t.Fatalf("会話の識別子が違う: %q, want %+v", p.Conversation, conv)
			}
			if p.User.ProfileRevision != 1 {
				t.Fatalf("番号が違う: %d", p.User.ProfileRevision)
			}
		}
		slices.Sort(handles)
		return handles
	}
	if first.ConversationID == "" {
		t.Fatal("会話の識別子がない")
	}
	if got := handlesOf(userA); !slices.Equal(got, []string{"userb"}) {
		t.Fatalf("userA の相手が違う: %v", got)
	}
	if got := handlesOf(userB); !slices.Equal(got, []string{"usera"}) {
		t.Fatalf("userB の相手が違う: %v", got)
	}
	if got := handlesOf(userC); len(got) != 0 {
		t.Fatalf("userC の相手が違う: %v", got)
	}

	// userC との会話が成立すると、両方に現れる(userC は、user_high の側である)。
	if _, err := appendOne(ctx, store, mustPair(t, userA, userC), userC, sendID2, "hi"); err != nil {
		t.Fatal(err)
	}
	if got := handlesOf(userA); !slices.Equal(got, []string{"userb", "userc"}) {
		t.Fatalf("userA の相手が違う: %v", got)
	}
	if got := handlesOf(userC); !slices.Equal(got, []string{"usera"}) {
		t.Fatalf("userC の相手が違う: %v", got)
	}
}

// PS-19、ADR-041、PF-16: 相手の読み取りは、利用者ごとの索引の範囲を読む。読む行の数は、その利用者の会話の数に限られ、
// 会話の表の全体に比例しない。主キーによる利用者の読み取りは、1行である。
func TestPresenceQueries_ReadBoundedRows(t *testing.T) {
	_, pool := newTestStore(t)
	const conversations = 3000
	owner := seedConversations(t, pool, conversations, 0)
	ownerID, err := toUUID(string(owner))
	if err != nil {
		t.Fatal(err)
	}
	// 会話を1つだけ持つ利用者。
	var peerText string
	if err := pool.QueryRow(context.Background(), "SELECT id::text FROM users WHERE handle = 'peer1'").Scan(&peerText); err != nil {
		t.Fatal(err)
	}
	peerID, err := toUUID(peerText)
	if err != nil {
		t.Fatal(err)
	}

	// 成立した会話の1つ。
	var convText string
	if err := pool.QueryRow(context.Background(), "SELECT id::text FROM conversations WHERE last_message_at IS NOT NULL LIMIT 1").Scan(&convText); err != nil {
		t.Fatal(err)
	}
	convID, err := toUUID(convText)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		call  func(ctx context.Context, q *sqlcgen.Queries) (int, error)
		want  int
		bound map[string]int64
	}{
		{"会話を1つ持つ利用者の相手", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListDirectPeers(ctx, peerID)
			return len(rows), err
		}, 1, map[string]int64{"conversations": 1, "users": 1}},
		{"すべての会話を持つ利用者の相手", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			rows, err := q.ListDirectPeers(ctx, ownerID)
			return len(rows), err
		}, conversations, map[string]int64{"conversations": conversations, "users": conversations + 1}},
		{"識別子による利用者", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			_, err := q.FindUserByID(ctx, peerID)
			return 1, err
		}, 1, map[string]int64{"users": 1}},
		// PF-16、ADR-048: 識別子による指定の、会話の読み取りは、主キーで1行である。
		{"識別子による会話", func(ctx context.Context, q *sqlcgen.Queries) (int, error) {
			_, err := q.FindEstablishedConversation(ctx, convID)
			return 1, err
		}, 1, map[string]int64{"conversations": 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 値に依らない実行計画は、同じ文を、何度か実行した後に使われる。同じ接続で、繰り返す。
			for i := range 6 {
				reads, n := readsOf(t, pool, func(ctx context.Context, q *sqlcgen.Queries) int {
					n, err := tt.call(ctx, q)
					if err != nil {
						t.Fatal(err)
					}
					return n
				})
				if i == 5 {
					t.Logf("読んだ行の数: %v", reads)
				}
				if n != tt.want {
					t.Fatalf("返した行の数が違う: %d, want %d", n, tt.want)
				}
				for name, read := range reads {
					if bound, ok := tt.bound[name]; !ok && read > 0 || ok && read > bound {
						t.Fatalf("%s を、%d 行読んだ(上限 %d): %v", name, read, bound, reads)
					}
				}
			}
		})
	}
}
