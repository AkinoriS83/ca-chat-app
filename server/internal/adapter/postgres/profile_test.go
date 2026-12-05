package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/AkinoriS83/ca-chat-app/server/internal/adapter/postgres/sqlcgen"
	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// プロフィールの置き換え(ADR-049)と、識別子による会話の読み取り(ADR-048)を確かめる。

func handleEdit(handle string) domain.ProfileEdit {
	return domain.ProfileEdit{Handle: domain.RestoreHandle(handle), HasHandle: true}
}

func nameEdit(name string) domain.ProfileEdit {
	return domain.ProfileEdit{DisplayName: domain.RestoreDisplayName(name), HasDisplayName: true}
}

func mustReplace(t *testing.T, store *Store, id domain.UserID, edit domain.ProfileEdit) (domain.User, bool) {
	t.Helper()
	user, changed, found, err := store.ReplaceProfile(context.Background(), id, edit)
	if err != nil || !found {
		t.Fatalf("置き換えられない: found = %v, %v", found, err)
	}
	return user, changed
}

// PF-01、PF-04、PF-07、PF-22: 置き換えは、渡した項目だけを変え、内容が変わる場合にだけ、番号を1増やす。
// 以前の識別名と表示名は、行に残らず、以前の識別名では、探せない。
func TestReplaceProfile(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	if alice.ProfileRevision != 1 {
		t.Fatalf("登録の完了の番号が違う: %d", alice.ProfileRevision)
	}

	user, changed := mustReplace(t, store, alice.ID, nameEdit("Alice A"))
	if !changed || user.Handle.String() != "alice" || user.DisplayName.String() != "Alice A" || user.ProfileRevision != 2 {
		t.Fatalf("表示名だけの置き換え: changed = %v, %+v", changed, user)
	}
	user, changed = mustReplace(t, store, alice.ID, handleEdit("alice2"))
	if !changed || user.Handle.String() != "alice2" || user.DisplayName.String() != "Alice A" || user.ProfileRevision != 3 {
		t.Fatalf("識別名だけの置き換え: changed = %v, %+v", changed, user)
	}
	both := domain.ProfileEdit{Handle: domain.RestoreHandle("alice3"), HasHandle: true, DisplayName: domain.RestoreDisplayName("Alice B"), HasDisplayName: true}
	user, changed = mustReplace(t, store, alice.ID, both)
	if !changed || user.Handle.String() != "alice3" || user.DisplayName.String() != "Alice B" || user.ProfileRevision != 4 {
		t.Fatalf("両方の置き換え: changed = %v, %+v", changed, user)
	}

	// PF-04: 同じ内容は、変えず、番号を増やさない。現在のプロフィールを返す。
	user, changed = mustReplace(t, store, alice.ID, both)
	if changed || user.Handle.String() != "alice3" || user.ProfileRevision != 4 {
		t.Fatalf("同じ内容: changed = %v, %+v", changed, user)
	}
	// PF-03: 自分の識別名の、大文字と小文字だけの変更は、変更である(比較は、区別する)。制約に当たらない。
	user, changed = mustReplace(t, store, alice.ID, handleEdit("Alice3"))
	if !changed || user.Handle.String() != "Alice3" || user.ProfileRevision != 5 {
		t.Fatalf("大文字と小文字だけの変更: changed = %v, %+v", changed, user)
	}

	// PF-07: 以前の識別名では、探せない。新しい識別名は、大文字と小文字を違えても、探せる。
	for _, old := range []string{"alice", "alice2"} {
		if _, found, err := store.FindByHandle(ctx, domain.RestoreHandle(old)); err != nil || found {
			t.Fatalf("以前の識別名 %q で、探せた: %v", old, err)
		}
	}
	if found, ok, err := store.FindByHandle(ctx, domain.RestoreHandle("ALICE3")); err != nil || !ok || found.ProfileRevision != 5 {
		t.Fatalf("新しい識別名で、探せない: %+v, %v", found, err)
	}
	// PF-22: 利用者の行は、1つであり、以前の値を持たない。
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE handle IN ('alice', 'alice2') OR display_name = 'Alice'").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 0 {
		t.Fatalf("以前の値が残っている: %d 行", rows)
	}
	// 居ない利用者は、見つからない。
	if _, _, found, err := store.ReplaceProfile(ctx, "00000000-0000-4000-8000-0000000000ff", nameEdit("x")); err != nil || found {
		t.Fatalf("居ない利用者: found = %v, %v", found, err)
	}
}

// PF-03、PF-07: 他の利用者が使っている識別名(大文字と小文字だけが異なるものを含む)には、置き換えられない。
// 何も変わらない(同時に渡した表示名も)。以前の識別名は、置き換えの直後から、他の利用者が使え、本人も、戻せる。
func TestReplaceProfile_HandleTaken(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	bob := mustUser(t, store, "bob@example.com", "bob", "Bob")

	edit := domain.ProfileEdit{Handle: domain.RestoreHandle("BOB"), HasHandle: true, DisplayName: domain.RestoreDisplayName("New"), HasDisplayName: true}
	if _, _, _, err := store.ReplaceProfile(ctx, alice.ID, edit); !errors.Is(err, port.ErrHandleTaken) {
		t.Fatalf("ErrHandleTaken でない: %v", err)
	}
	if user, _, _ := store.FindByID(ctx, alice.ID); user.DisplayName.String() != "Alice" || user.ProfileRevision != 1 {
		t.Fatalf("変わった: %+v", user)
	}

	mustReplace(t, store, alice.ID, handleEdit("alice_new"))
	// 以前の識別名は、bob の変更と、登録の完了に使える。
	if _, changed := mustReplace(t, store, bob.ID, handleEdit("Alice")); !changed {
		t.Fatal("以前の識別名に、変えられない")
	}
	mustReplace(t, store, bob.ID, handleEdit("bob"))
	carol := mustUser(t, store, "carol@example.com", "alice", "Carol")
	if carol.Handle.String() != "alice" {
		t.Fatalf("以前の識別名で、登録できない: %+v", carol)
	}
	// carol が使っている間は、alice は、戻せない。
	if _, _, _, err := store.ReplaceProfile(ctx, alice.ID, handleEdit("alice")); !errors.Is(err, port.ErrHandleTaken) {
		t.Fatalf("ErrHandleTaken でない: %v", err)
	}
}

// holdProfileUpdate は、プロフィールの更新を、トランザクションの中で行い、確定せずに止めておく(DD-05)。
func holdProfileUpdate(t *testing.T, store *Store, id domain.UserID, params sqlcgen.UpdateUserProfileParams) (commit func(), rollback func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := store.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := toUUID(string(id))
	if err != nil {
		t.Fatal(err)
	}
	params.ID = uid
	if _, err := sqlcgen.New(tx).UpdateUserProfile(ctx, params); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	return func() {
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}, func() {
			_ = tx.Rollback(ctx)
		}
}

// PF-01: 2つの端末が、別の項目を、ほぼ同時に保存すると、後の保存は、先の確定を待ち、先の変更を保ったまま、
// 自分の項目だけを置き換える。番号は、確定の順に、1ずつ増える。
func TestReplaceProfile_ConcurrentDifferentFields(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")

	commit, _ := holdProfileUpdate(t, store, alice.ID, sqlcgen.UpdateUserProfileParams{DisplayName: pgtype.Text{String: "Alice A", Valid: true}})
	var later domain.User
	var changed bool
	done := startAndAwaitLockWait(t, pool, func() error {
		var err error
		later, changed, _, err = store.ReplaceProfile(context.Background(), alice.ID, handleEdit("alice2"))
		return err
	})
	commit()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !changed || later.Handle.String() != "alice2" || later.DisplayName.String() != "Alice A" || later.ProfileRevision != 3 {
		t.Fatalf("先の変更を、戻した: changed = %v, %+v", changed, later)
	}
}

// PF-04: 同じ内容の保存が、先の確定を待った後は、変更がないものとして、番号を増やさない。
func TestReplaceProfile_ConcurrentSameContent(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")

	commit, _ := holdProfileUpdate(t, store, alice.ID, sqlcgen.UpdateUserProfileParams{DisplayName: pgtype.Text{String: "Alice A", Valid: true}})
	var later domain.User
	var changed bool
	done := startAndAwaitLockWait(t, pool, func() error {
		var err error
		later, changed, _, err = store.ReplaceProfile(context.Background(), alice.ID, nameEdit("Alice A"))
		return err
	})
	commit()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if changed || later.DisplayName.String() != "Alice A" || later.ProfileRevision != 2 {
		t.Fatalf("番号を増やした: changed = %v, %+v", changed, later)
	}
}

// PF-03: 同じ識別名を、2人の識別名とする完了(保存どうし、保存と登録の完了)が同時に行われると、完了するのは1つである。
// 先が取り消された場合は、後が完了する。
func TestReplaceProfile_ConcurrentSameHandle(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	bob := mustUser(t, store, "bob@example.com", "bob", "Bob")
	taken := sqlcgen.UpdateUserProfileParams{Handle: pgtype.Text{String: "shared", Valid: true}}

	t.Run("保存どうし", func(t *testing.T) {
		commit, _ := holdProfileUpdate(t, store, alice.ID, taken)
		done := startAndAwaitLockWait(t, pool, func() error {
			_, _, _, err := store.ReplaceProfile(context.Background(), bob.ID, handleEdit("SHARED"))
			return err
		})
		commit()
		if err := <-done; !errors.Is(err, port.ErrHandleTaken) {
			t.Fatalf("ErrHandleTaken でない: %v", err)
		}
	})
	t.Run("保存と登録の完了", func(t *testing.T) {
		commit, _ := holdProfileUpdate(t, store, alice.ID, sqlcgen.UpdateUserProfileParams{Handle: pgtype.Text{String: "shared2", Valid: true}})
		putSignup(t, store, "carol@example.com", "carol-credential", testNow.Add(time.Hour))
		done := startAndAwaitLockWait(t, pool, func() error {
			_, _, err := completeSignup(context.Background(), store, "carol-credential", "Shared2", "Carol", testNow)
			return err
		})
		commit()
		if err := <-done; !errors.Is(err, port.ErrHandleTaken) {
			t.Fatalf("ErrHandleTaken でない: %v", err)
		}
	})
	t.Run("先が取り消された", func(t *testing.T) {
		_, rollback := holdProfileUpdate(t, store, alice.ID, sqlcgen.UpdateUserProfileParams{Handle: pgtype.Text{String: "shared3", Valid: true}})
		var user domain.User
		done := startAndAwaitLockWait(t, pool, func() error {
			var err error
			user, _, _, err = store.ReplaceProfile(context.Background(), bob.ID, handleEdit("shared3"))
			return err
		})
		rollback()
		if err := <-done; err != nil || user.Handle.String() != "shared3" {
			t.Fatalf("完了しない: %+v, %v", user, err)
		}
	})
}

// PF-16、ADR-048: 成立した会話を、識別子で読む。成立していない行と、存在しない識別子は、見つからない。
func TestFindConversation(t *testing.T) {
	store, pool := newTestStoreWithUsers(t)
	ctx := context.Background()

	msg, err := appendOne(ctx, store, mustPair(t, userB, userA), userB, sendID1, "hello")
	if err != nil {
		t.Fatal(err)
	}
	conv, found, err := store.FindConversation(ctx, msg.ConversationID)
	if err != nil || !found {
		t.Fatalf("found = %v, %v", found, err)
	}
	if conv.ID != msg.ConversationID || conv.Pair != mustPair(t, userA, userB) {
		t.Fatalf("会話が違う: %+v", conv)
	}

	var pending string
	if err := pool.QueryRow(ctx, "INSERT INTO conversations (user_low, user_high) VALUES ($1, $2) RETURNING id::text", string(userA), string(userC)).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	for _, id := range []domain.ConversationID{domain.ConversationID(pending), "00000000-0000-4000-8000-0000000000ff"} {
		if _, found, err := store.FindConversation(ctx, id); err != nil || found {
			t.Fatalf("%q: found = %v, %v", id, found, err)
		}
	}
}
