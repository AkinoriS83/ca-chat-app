-- name: FindUserByHandle :one
-- 識別名の照合では、大文字と小文字を区別しない(RL-D6)。索引 users_handle_key を使う。
SELECT id, handle, display_name, profile_revision
FROM users
WHERE lower(handle) = lower(sqlc.arg(handle)::text);

-- name: FindUserByContact :one
SELECT id, handle, display_name, profile_revision, secret_hash
FROM users
WHERE contact = $1;

-- name: InsertUser :one
INSERT INTO users (contact, handle, display_name, secret_hash)
VALUES ($1, $2, $3, $4)
RETURNING id, profile_revision;

-- name: FindUserByID :one
-- 識別子による指定の相手と、会話の成立のときの参加者を読む(ADR-048、ADR-049)。主キーで引く。
SELECT id, handle, display_name, profile_revision
FROM users
WHERE id = $1;

-- name: FindAccountByID :one
-- 本人の、連絡先と、保管した秘密を読む(ADR-046)。本人のユースケースだけが使う。
SELECT id, handle, display_name, profile_revision, contact, secret_hash
FROM users
WHERE id = $1;

-- name: LockUserForReplacement :one
-- その利用者についての置き換えを、直列にする(ADR-044)。キーを変えない更新のための排他で読む。
-- 条件付きの、ログイン状態の作成と、再設定の申し込みを置く文は、同じ行の共有の排他を取るため、確定まで待つ。
SELECT id
FROM users
WHERE id = $1
FOR NO KEY UPDATE;

-- name: FindSecretHashByID :one
SELECT secret_hash
FROM users
WHERE id = $1;

-- name: UpdateUserSecret :execrows
UPDATE users SET secret_hash = $2 WHERE id = $1;

-- name: UpdateUserContact :execrows
UPDATE users SET contact = $2 WHERE id = $1;

-- name: UpdateUserProfile :one
-- 渡された項目(NULL の項目は、そのまま)を置き換え、プロフィールの番号を1増やす(ADR-049)。置き換えた後の内容が、
-- 置き換える前と異なる場合にだけ、行を改め、改めた行を返す。識別名の比較は、大文字と小文字を区別する。
-- 同じ利用者の更新が確定していなければ、その確定を待ち、確定した行について、条件と、置き換える値を評価し直す
-- (別の項目を書き換えた、先の保存を、以前の値に戻さない。PF-01)。識別名の一意性は、users_handle_key が保つ。
UPDATE users
SET handle           = COALESCE(sqlc.narg(handle)::text, handle),
    display_name     = COALESCE(sqlc.narg(display_name)::text, display_name),
    profile_revision = profile_revision + 1
WHERE id = sqlc.arg(id)
  AND (handle, display_name) IS DISTINCT FROM
      (COALESCE(sqlc.narg(handle)::text, handle), COALESCE(sqlc.narg(display_name)::text, display_name))
RETURNING id, handle, display_name, profile_revision;
