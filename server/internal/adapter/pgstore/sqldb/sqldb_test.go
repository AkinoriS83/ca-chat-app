package sqldb

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// 橋渡しだけで決まる振る舞いを、テストのための PostgreSQL(compose.yaml の postgres-test)に対して確かめる。
// 保管のアダプターのテストと、同時に実行されるため、このパッケージだけが使う表(sqldb_test_items)を使う。
// 接続の指定がない場合は、飛ばさずに、失敗する。

var ctx = context.Background()

// openTestDB は、保管先を開き、空の表(sqldb_test_items)を用意する。
func openTestDB(t *testing.T) *DB {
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
	d, err := Open(ctx, url, strings.TrimRight(string(raw), "\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Close() })
	if _, err := exec(d, `CREATE TABLE IF NOT EXISTS sqldb_test_items (id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY, name TEXT NOT NULL UNIQUE)`); err != nil {
		t.Fatal(err)
	}
	if _, err := exec(d, `TRUNCATE sqldb_test_items RESTART IDENTITY`); err != nil {
		t.Fatal(err)
	}
	return d
}

// exec は、1つの文を、トランザクションの中で実行し、変わった行の数を返す。
func exec(d *DB, query statement, args ...any) (affected int64, err error) {
	err = d.InTx(ctx, func(tx *Tx) error {
		n, err := tx.Exec(ctx, query, args...)
		affected = n
		return err
	})
	return affected, err
}

// scanNames は、Query の each として、名前を集める。
func scanNames(got *[]string) func(scan func(dest ...any) error) error {
	return func(scan func(dest ...any) error) error {
		var name string
		if err := scan(&name); err != nil {
			return err
		}
		*got = append(*got, name)
		return nil
	}
}

func names(t *testing.T, d *DB) []string {
	t.Helper()
	var got []string
	if err := d.Query(ctx, scanNames(&got), `SELECT name FROM sqldb_test_items ORDER BY id`); err != nil {
		t.Fatal(err)
	}
	return got
}

// 変わった行の数、行がない場合、複数の行。
func TestExecQueryRowQuery(t *testing.T) {
	d := openTestDB(t)
	if n, err := exec(d, `INSERT INTO sqldb_test_items (name) VALUES ($1), ($2)`, "a", "b"); err != nil || n != 2 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}
	// 制約に当たれば、何もしない書き方では、変わった行の数が、0 になる。
	if n, err := exec(d, `INSERT INTO sqldb_test_items (name) VALUES ($1) ON CONFLICT DO NOTHING`, "a"); err != nil || n != 0 {
		t.Fatalf("変わった行の数が違う: %d %v", n, err)
	}

	var name string
	if found, err := d.QueryRow(ctx, `SELECT name FROM sqldb_test_items WHERE name = $1`, "b").Scan(&name); err != nil || !found || name != "b" {
		t.Errorf("行を読めない: %v %v %q", found, err, name)
	}
	// 行がない場合は、エラーとせず、found が false になる。
	if found, err := d.QueryRow(ctx, `SELECT name FROM sqldb_test_items WHERE name = $1`, "zzz").Scan(&name); err != nil || found {
		t.Errorf("行がない場合の結果が違う: %v %v", found, err)
	}
	// 入れた行を返す文で、制約に当たって、入らなかった場合も、found が false になる。
	if found, err := d.QueryRow(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1) ON CONFLICT DO NOTHING RETURNING name`, "a").Scan(&name); err != nil || found {
		t.Errorf("入らなかった場合の結果が違う: %v %v", found, err)
	}
	// 文の誤りは、エラーになる。
	if _, err := d.QueryRow(ctx, `SELECT nothing FROM sqldb_test_items`).Scan(&name); err == nil {
		t.Error("文の誤りが、エラーにならない")
	}
	if _, err := exec(d, `INSERT INTO sqldb_test_items (nothing) VALUES ($1)`, "x"); err == nil {
		t.Error("文の誤りが、エラーにならない")
	}

	if got := names(t, d); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("複数の行が違う: %v", got)
	}
	// each が、エラーを返した場合は、そこで、やめて、そのエラーを返す。読み終えた後に、次の問い合わせを行える。
	stop := errors.New("やめる")
	calls := 0
	err := d.Query(ctx, func(func(dest ...any) error) error { calls++; return stop }, `SELECT name FROM sqldb_test_items`)
	if !errors.Is(err, stop) || calls != 1 {
		t.Errorf("each のエラーの扱いが違う: %v %d", err, calls)
	}
	if got := names(t, d); len(got) != 2 {
		t.Errorf("読み終えた後の問い合わせが違う: %v", got)
	}
}

// トランザクション: 関数が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。
func TestInTx(t *testing.T) {
	d := openTestDB(t)
	if err := d.InTx(ctx, func(tx *Tx) error {
		if n, err := tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "committed"); err != nil || n != 1 {
			t.Errorf("変わった行の数が違う: %d %v", n, err)
		}
		// トランザクションの中で、自分の書き込みを、読める。
		var name string
		if found, err := tx.QueryRow(ctx, `SELECT name FROM sqldb_test_items`).Scan(&name); err != nil || !found || name != "committed" {
			t.Errorf("トランザクションの中で、読めない: %v %v %q", found, err, name)
		}
		// 書き込む文が返す、複数の行を読み、続けて、次の文を発行できる。
		var got []string
		if err := tx.Query(ctx, scanNames(&got), `INSERT INTO sqldb_test_items (name) VALUES ($1), ($2) RETURNING name`, "x", "y"); err != nil || len(got) != 2 {
			t.Errorf("書き込む文の結果を、読めない: %v %v", got, err)
		}
		got = nil
		if err := tx.Query(ctx, scanNames(&got), `DELETE FROM sqldb_test_items WHERE name <> $1 RETURNING name`, "committed"); err != nil || len(got) != 2 {
			t.Errorf("除いた行を、読めない: %v %v", got, err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	sentinel := errors.New("取り消す")
	err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "rolled back"); err != nil {
			return err
		}
		return sentinel
	})
	if err != sentinel {
		t.Errorf("関数のエラーが、そのまま返らない: %v", err)
	}
	// 異常(パニック)でも、取り消す。接続は、返る。
	func() {
		defer func() { _ = recover() }()
		_ = d.InTx(ctx, func(tx *Tx) error {
			_, _ = tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "panicked")
			panic("テストのための異常")
		})
	}()
	if got := names(t, d); len(got) != 1 || got[0] != "committed" {
		t.Errorf("取り消したはずの行が、残っている: %v", got)
	}
}

// ScanUnique: 書き換える文が、重複を許さない制約に当たった場合は、エラーとせず、conflict が true になる。当たった値は、返らない。
// ほかのエラーは、エラーのままである。
func TestScanUnique(t *testing.T) {
	d := openTestDB(t)
	if _, err := exec(d, `INSERT INTO sqldb_test_items (name) VALUES ($1), ($2)`, "a", "b"); err != nil {
		t.Fatal(err)
	}
	const rename = `UPDATE sqldb_test_items SET name = $2 WHERE name = $1 RETURNING name`
	var name string
	if found, conflict, err := d.QueryRow(ctx, rename, "a", "c").ScanUnique(&name); err != nil || !found || conflict || name != "c" {
		t.Errorf("書き換えた行を読めない: %v %v %v %q", found, conflict, err, name)
	}
	if found, conflict, err := d.QueryRow(ctx, rename, "zzz", "d").ScanUnique(&name); err != nil || found || conflict {
		t.Errorf("行がない場合の結果が違う: %v %v %v", found, conflict, err)
	}
	name = ""
	if found, conflict, err := d.QueryRow(ctx, rename, "c", "b").ScanUnique(&name); err != nil || found || !conflict || name != "" {
		t.Errorf("制約に当たった場合の結果が違う: %v %v %v %q", found, conflict, err, name)
	}
	if _, conflict, err := d.QueryRow(ctx, `UPDATE sqldb_test_items SET name = NULL RETURNING name`).ScanUnique(&name); err == nil || conflict {
		t.Errorf("ほかの制約のエラーの扱いが違う: %v %v", conflict, err)
	}

	// トランザクションの中で当たった場合は、続く文が、受け付けられず、取り消すと、何も残らない。
	stop := errors.New("取り消す")
	err := d.InTx(ctx, func(tx *Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES ($1)`, "e"); err != nil {
			return err
		}
		if found, conflict, err := tx.QueryRow(ctx, rename, "e", "b").ScanUnique(&name); err != nil || found || !conflict {
			t.Errorf("制約に当たった場合の結果が違う: %v %v %v", found, conflict, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM sqldb_test_items`); err == nil {
			t.Error("制約に当たった後の文が、受け付けられた")
		}
		return stop
	})
	if err != stop {
		t.Errorf("関数のエラーが、そのまま返らない: %v", err)
	}
	if got := names(t, d); len(got) != 2 || got[0] != "c" || got[1] != "b" {
		t.Errorf("行が違う: %v", got)
	}
}

// 接続の指定を読めない場合と、接続できない場合のエラーは、接続の指定の中の秘密と、パスワードを、含めない。
func TestOpenErrorsHideSecrets(t *testing.T) {
	const bad = "postgres://user:embedded-password@host:notaport/db"
	_, err := Open(ctx, bad, "given-password")
	if err == nil {
		t.Fatal("読めない指定が、受け付けられた")
	}
	for _, secret := range []string{"embedded-password", "given-password"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("エラーの文面に、%s が含まれている: %v", secret, err)
		}
	}

	// 誤ったパスワードでは、接続できない。
	url := os.Getenv("CHAT_TEST_PG_URL")
	if url == "" {
		t.Fatal("CHAT_TEST_PG_URL が、指定されていない。make server-test で実行する")
	}
	_, err = Open(ctx, url, "wrong-password-for-test")
	if err == nil {
		t.Fatal("誤ったパスワードで、接続できた")
	}
	if strings.Contains(err.Error(), "wrong-password-for-test") {
		t.Errorf("エラーの文面に、パスワードが含まれている: %v", err)
	}
}

// Exec は、1つの文を実行して確定し、変わった行の数を返す。制約に当たって入らなかった書き込みは、0 になる。
func TestExec(t *testing.T) {
	d := openTestDB(t)
	const insert = `INSERT INTO sqldb_test_items (name) VALUES ($1) ON CONFLICT DO NOTHING`
	for i, want := range []int64{1, 0} {
		if n, err := d.Exec(ctx, insert, "a"); err != nil || n != want {
			t.Errorf("%d 回目: 変わった行の数が違う: got %d, want %d (%v)", i+1, n, want, err)
		}
	}
	var got []string
	if err := d.Query(ctx, scanNames(&got), `SELECT name FROM sqldb_test_items`); err != nil || len(got) != 1 {
		t.Errorf("確定していない: %v %v", got, err)
	}
	if _, err := d.Exec(ctx, `INSERT INTO sqldb_test_items (name) VALUES (NULL)`); err == nil {
		t.Error("失敗した文が、エラーにならない")
	}
}
