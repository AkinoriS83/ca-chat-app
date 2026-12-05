-- name: FindUserByHandle :one
-- 識別名の照合では、大文字と小文字を区別しない(RL-D6)。索引 users_handle_key を使う。
SELECT id, handle, display_name
FROM users
WHERE lower(handle) = lower(sqlc.arg(handle)::text);

-- name: FindUserByContact :one
SELECT id, handle, display_name, secret_hash
FROM users
WHERE contact = $1;

-- name: InsertUser :one
INSERT INTO users (contact, handle, display_name, secret_hash)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: FindUserByID :one
-- プレゼンスの変化を届けるときに、変わった利用者の識別名を読む(ADR-041)。主キーで引く。
SELECT id, handle, display_name
FROM users
WHERE id = $1;

-- name: FindAccountByID :one
-- 本人の、連絡先と、保管した秘密を読む(ADR-046)。本人のユースケースだけが使う。
SELECT id, handle, display_name, contact, secret_hash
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
