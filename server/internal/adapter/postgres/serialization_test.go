package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AkinoriS83/ca-chat-app/server/internal/application/port"
	"github.com/AkinoriS83/ca-chat-app/server/internal/domain"
)

// 置き換えと前後する書き込みを、直列にすることを確かめる(SC-08、SC-21。ADR-044、DD-08)。
//
// 置き換えのトランザクションを、関数の中で止めておき、別の接続から、書き込みを行う。書き込みが、排他を待っていることを、
// 保管先の接続の一覧(pg_stat_activity)で確かめてから、置き換えを確定する。書き込みが、待たずに終わった場合は、
// そのまま確定し、後の確かめで、失敗する(共有の排他を欠いた問い合わせを、検出する)。

// heldReplacement は、関数の中で止めてある、置き換えのトランザクションである。
type heldReplacement struct {
	release chan struct{}
	done    chan error
}

// holdReplacement は、置き換えのトランザクションを始め、直列にして、fn を行った後、release まで止めておく。
// fn を終えてから戻る。
func holdReplacement(t *testing.T, store *Store, user domain.UserID, fn func(ctx context.Context, w port.AccountWriter) error) *heldReplacement {
	t.Helper()
	h := &heldReplacement{release: make(chan struct{}), done: make(chan error, 1)}
	ready := make(chan error, 1)
	go func() {
		h.done <- store.InAccountTransaction(context.Background(), func(ctx context.Context, w port.AccountWriter) error {
			if err := w.SerializeReplacements(ctx, user); err != nil {
				ready <- err
				return err
			}
			if err := fn(ctx, w); err != nil {
				ready <- err
				return err
			}
			ready <- nil
			<-h.release
			return nil
		})
	}()
	if err := <-ready; err != nil {
		t.Fatal(err)
	}
	return h
}

// commit は、止めてある置き換えを確定する。
func (h *heldReplacement) commit(t *testing.T) {
	t.Helper()
	close(h.release)
	if err := <-h.done; err != nil {
		t.Fatal(err)
	}
}

// startAndAwaitLockWait は、op を別の処理で始め、op が、排他を待つ接続として見えるまで待つ。
// op が、待たずに終わった場合は、そのまま戻る。どちらの場合も、op の終わりを受ける channel を返す。
func startAndAwaitLockWait(t *testing.T, pool *pgxpool.Pool, op func() error) chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- op() }()

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var waiting int
		if err := pool.QueryRow(context.Background(),
			"SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			return done
		}
		select {
		case err := <-done:
			// 待たずに終わった。確定の後の確かめで、失敗する。
			replay := make(chan error, 1)
			replay <- err
			return replay
		default:
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("排他を待つ接続が、見えない")
	return nil
}

// SC-08: 秘密の置き換えが確定する前に始めた、以前の秘密でのログイン状態の作成は、確定を待ち、作られない。
func TestCreateSession_WaitsForSecretReplacement(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")

	held := holdReplacement(t, store, alice.ID, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.ReplaceSecret(ctx, alice.ID, "new-hash"); err != nil {
			return err
		}
		_, err := w.RevokeSessions(ctx, alice.ID, "")
		return err
	})
	var created bool
	done := startAndAwaitLockWait(t, pool, func() error {
		var err error
		_, created, err = store.Sessions().Create(context.Background(), "late", alice.ID, "stored-hash-of-alice", testNow.Add(time.Hour))
		return err
	})
	held.commit(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if created || countRows(t, pool, "sessions") != 0 {
		t.Fatal("置き換えの後に、以前の秘密でのログイン状態が、残った")
	}
	// 新しい秘密では、作られる。
	if _, created, err := store.Sessions().Create(context.Background(), "new", alice.ID, "new-hash", testNow.Add(time.Hour)); err != nil || !created {
		t.Fatalf("新しい秘密で、作られない: %v, %v", created, err)
	}
}

// SC-08: ログイン状態の作成が、置き換えより先に確定した場合は、置き換えが、それを無効にする。
func TestCreateSession_BeforeReplacementIsRevoked(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	if _, created, err := store.Sessions().Create(ctx, "early", alice.ID, "stored-hash-of-alice", testNow.Add(time.Hour)); err != nil || !created {
		t.Fatal(created, err)
	}
	err := replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		if err := w.ReplaceSecret(ctx, alice.ID, "new-hash"); err != nil {
			return err
		}
		_, err := w.RevokeSessions(ctx, alice.ID, "")
		return err
	})
	if err != nil || countRows(t, pool, "sessions") != 0 {
		t.Fatalf("置き換えが、先に作られたログイン状態を、無効にしていない: %v", err)
	}
}

// SC-08: 2つの置き換えは、直列になる。後の置き換えは、先の置き換えが無効にしたログイン状態が、有効でないことを見る。
func TestReplacements_AreSerialized(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	other, _, err := store.Sessions().Create(context.Background(), "other", alice.ID, "stored-hash-of-alice", testNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	// 再設定の完了(すべてを無効にする)を、止めておく。
	held := holdReplacement(t, store, alice.ID, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.ReplaceSecret(ctx, alice.ID, "reset-hash"); err != nil {
			return err
		}
		_, err := w.RevokeSessions(ctx, alice.ID, "")
		return err
	})
	// 無効になるログイン状態による、秘密の変更。
	var valid bool
	done := startAndAwaitLockWait(t, pool, func() error {
		return replace(context.Background(), store, alice.ID, func(w port.AccountWriter) error {
			var err error
			if valid, err = w.ConfirmSession(context.Background(), other.ID, testNow); err != nil || !valid {
				return err
			}
			return w.ReplaceSecret(context.Background(), alice.ID, "changed-hash")
		})
	})
	held.commit(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if valid {
		t.Fatal("後の置き換えが、無効にしたログイン状態を、有効と見た")
	}
	if account, _, _ := store.FindAccount(context.Background(), alice.ID); account.Secret != "reset-hash" {
		t.Fatalf("先の置き換えの後に、秘密が変わった: %q", account.Secret)
	}
}

// SC-21: 連絡先の置き換えが確定する前に始めた、以前の連絡先での、再設定の申し込みを置く操作は、確定を待ち、置かれない。
func TestPlaceSecretReset_WaitsForContactReplacement(t *testing.T) {
	store, pool := newTestStore(t)
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")

	held := holdReplacement(t, store, alice.ID, func(ctx context.Context, w port.AccountWriter) error {
		if err := w.ReplaceContact(ctx, alice.ID, domain.RestoreContact("alice-new@example.com")); err != nil {
			return err
		}
		return w.DiscardSecretResets(ctx, alice.ID)
	})
	var placed bool
	done := startAndAwaitLockWait(t, pool, func() error {
		var err error
		_, placed, err = store.SecretResets().PlaceForContact(context.Background(), domain.RestoreContact("alice@example.com"), "late", testNow.Add(time.Hour))
		return err
	})
	held.commit(t)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if placed || countRows(t, pool, "secret_resets") != 0 {
		t.Fatal("置き換えの後に、以前の連絡先での申し込みが、残った")
	}
}

// SC-21: 再設定の申し込みを置く操作が、連絡先の置き換えより先の場合は、置き換えが、それを消す。
func TestPlaceSecretReset_BeforeContactReplacementIsDiscarded(t *testing.T) {
	store, pool := newTestStore(t)
	ctx := context.Background()
	alice := mustUser(t, store, "alice@example.com", "alice", "Alice")
	placeReset(t, store, "alice@example.com", "early", testNow.Add(time.Hour))
	err := replace(ctx, store, alice.ID, func(w port.AccountWriter) error {
		if err := w.ReplaceContact(ctx, alice.ID, domain.RestoreContact("alice-new@example.com")); err != nil {
			return err
		}
		return w.DiscardSecretResets(ctx, alice.ID)
	})
	if err != nil || countRows(t, pool, "secret_resets") != 0 {
		t.Fatalf("置き換えが、先に置かれた申し込みを、消していない: %v", err)
	}
}
