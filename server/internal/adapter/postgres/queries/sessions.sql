-- name: InsertSessionIfSecretUnchanged :one
-- 保管した秘密が、照合に使った値のままであれば、ログイン状態を作る(ADR-044)。確かめることと、作ることを、
-- 1つの文で行う。利用者の行を、共有の排他で読み、秘密の置き換えと直列にする。置き換えが確定していなければ、
-- その確定を待ち、条件を評価し直す。行が得られなければ、作られない(行を返さない)。
WITH target AS (
    SELECT u.id AS target_id
    FROM users u
    WHERE u.id = sqlc.arg(user_id) AND u.secret_hash = sqlc.arg(verified_secret_hash)
    FOR SHARE
)
INSERT INTO sessions (credential_digest, user_id, expires_at)
SELECT sqlc.arg(credential_digest), target_id, sqlc.arg(expires_at)
FROM target
RETURNING sessions.id;

-- name: FindSession :one
-- 有効かどうかは、「now が、期限より前」で判定する(domain.Session.ValidAt と同じである)。
SELECT s.id, s.user_id, s.expires_at, u.handle, u.display_name, u.profile_revision
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.credential_digest = sqlc.arg(credential_digest) AND s.expires_at > sqlc.arg(now)::timestamptz;

-- name: DeleteSession :one
-- 無効にすることは、行の削除で表す。無効にした行を、残さない。
DELETE FROM sessions
WHERE credential_digest = $1
RETURNING id;

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions
WHERE expires_at <= sqlc.arg(now)::timestamptz;

-- name: FindSessionForReplacement :one
-- 置き換えのトランザクションの中で、ログイン状態が、now の時点で有効であるかを確かめ直す(ADR-044)。
SELECT id
FROM sessions
WHERE id = sqlc.arg(id) AND expires_at > sqlc.arg(now)::timestamptz;

-- name: DeleteUserSessionsExcept :many
-- 利用者のログイン状態を、除くもののほかは、すべて削除する(ADR-044)。除くものがない場合は、NULL を渡す。
-- 索引 sessions_user_id_idx を使う。
DELETE FROM sessions
WHERE user_id = sqlc.arg(user_id)
  AND (sqlc.narg(except_id)::uuid IS NULL OR id <> sqlc.narg(except_id)::uuid)
RETURNING id;
