// Package sqldb は、保管のアダプターの、問い合わせを発行する口である。
// database/sql と、ドライバを import できるのは、このパッケージだけである(ADR-0004)。
//
// 口は、問い合わせの文を、パッケージの外に名前を公開しない、文字列の型(statement)で受け取る。
// 口の外から渡せる文は、文字列の定数に限られ、値を連結した文と、書式で作った文は、コンパイルできない。
// 値は、文とは別の引数で渡す。
//
// 口は、database/sql への橋渡しだけを行う。この中で、文を組み立てない(レビューで確かめる)。
package sqldb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// statement は、問い合わせの文。名前を公開しないため、口の外からは、文字列の定数だけを渡せる。
type statement string

// DB は、開いた保管先。
type DB struct {
	db *sql.DB
}

// Tx は、1つのトランザクション。InTx の関数の中でだけ、使える。
type Tx struct {
	tx *sql.Tx
}

// Row は、QueryRow の結果。
type Row struct {
	row *sql.Row
}

// Scan は、行を、dest に読む。行がない場合は、エラーとせず、found を false にする。
func (r Row) Scan(dest ...any) (found bool, err error) {
	err = r.row.Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// uniqueViolation は、重複を許さない制約に当たったことを示す、PostgreSQL のエラーの符号。
const uniqueViolation = "23505"

// ScanUnique は、制約のある項目を書き換える文が返す行を、Scan と同じく、dest に読む。
//
// 重複を許さない制約に当たった場合は、エラーとせず、conflict を true にする。ドライバのエラーは、当たったキーの値を持つため、
// 返さない(ADR-0004)。トランザクションの中で当たった場合は、続く文が、受け付けられない。取り消す。
func (r Row) ScanUnique(dest ...any) (found, conflict bool, err error) {
	found, err = r.Scan(dest...)
	var violation *pgconn.PgError
	if errors.As(err, &violation) && violation.Code == uniqueViolation {
		return false, true, nil
	}
	return found, false, err
}

// Open は、PostgreSQL を開き、接続できることを確かめる。
//
// url は、接続の指定(postgres://<利用者>@<名前>:<ポート>/<データベース>)であり、パスワードを、含めない。
// パスワードは、接続の設定に入れる。エラーの文面に、接続の指定と、パスワードを含めない。
func Open(ctx context.Context, url, password string) (*DB, error) {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		// ドライバのエラーは、接続の指定の内容を含みうるため、包まない。
		return nil, errors.New("sqldb: 接続の指定を、読めなかった")
	}
	cfg.Password = password
	db := stdlib.OpenDB(*cfg)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("sqldb: 保管先に、接続できなかった: %w", err)
	}
	return &DB{db: db}, nil
}

// Close は、保管先を閉じる。
func (d *DB) Close() error { return d.db.Close() }

// QueryRow は、1行を読む。読むのは、戻り値の Scan を呼んだ時点である。
func (d *DB) QueryRow(ctx context.Context, query statement, args ...any) Row {
	return Row{row: d.db.QueryRowContext(ctx, string(query), args...)}
}

// Query は、複数の行を、行ごとに、each に渡し、読み終えて、閉じてから、戻る。each が、エラーを返した場合は、そこで、やめる。
func (d *DB) Query(ctx context.Context, each func(scan func(dest ...any) error) error, query statement, args ...any) error {
	rows, err := d.db.QueryContext(ctx, string(query), args...)
	if err != nil {
		return err
	}
	return readRows(rows, each)
}

// readRows は、行ごとに、each に渡し、閉じてから、戻る。
func readRows(rows *sql.Rows, each func(scan func(dest ...any) error) error) (err error) {
	defer func() {
		if cerr := rows.Close(); cerr != nil && err == nil {
			err = cerr
		}
	}()
	for rows.Next() {
		if err := each(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// Exec は、1つの文を実行し、変わった行の数を返す。文は、それだけで確定する。
func (d *DB) Exec(ctx context.Context, query statement, args ...any) (affected int64, err error) {
	res, err := d.db.ExecContext(ctx, string(query), args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// InTx は、fn を、1つのトランザクションの中で呼ぶ。
//
// fn が、エラーを返した場合は、取り消して、そのエラーを、そのまま返す。返さなかった場合は、コミットする。
func (d *DB) InTx(ctx context.Context, fn func(tx *Tx) error) error {
	tx, err := d.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqldb: トランザクションを始められなかった: %w", err)
	}
	// コミットの後では、何もしない。fn の中の異常(パニック)でも、取り消す。
	defer func() { _ = tx.Rollback() }()
	if err := fn(&Tx{tx: tx}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqldb: コミットできなかった: %w", err)
	}
	return nil
}

// Exec は、文を実行し、変わった行の数を返す。
func (t *Tx) Exec(ctx context.Context, query statement, args ...any) (affected int64, err error) {
	res, err := t.tx.ExecContext(ctx, string(query), args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// QueryRow は、1行を読む。読むのは、戻り値の Scan を呼んだ時点である。
func (t *Tx) QueryRow(ctx context.Context, query statement, args ...any) Row {
	return Row{row: t.tx.QueryRowContext(ctx, string(query), args...)}
}

// Query は、複数の行を、DB.Query と同じ形で読む。読み終えて、閉じてから、戻るため、続けて、次の文を発行できる。
func (t *Tx) Query(ctx context.Context, each func(scan func(dest ...any) error) error, query statement, args ...any) error {
	rows, err := t.tx.QueryContext(ctx, string(query), args...)
	if err != nil {
		return err
	}
	return readRows(rows, each)
}
