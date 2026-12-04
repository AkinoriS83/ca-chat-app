-- name: PlaceSecretResetForContact :one
-- 連絡先が、登録されている利用者のものであれば、その利用者の申し込みを置き、以前のものを置き換える(ADR-045)。
-- 調べることと、置くことを、1つの文で行う。利用者の行を、共有の排他で読み、連絡先の置き換えと直列にする
-- (ADR-044)。行が得られなければ、置かれない(行を返さない)。
WITH target AS (
    SELECT u.id AS target_id
    FROM users u
    WHERE u.contact = sqlc.arg(contact)
    FOR SHARE
)
INSERT INTO secret_resets (user_id, credential_digest, expires_at)
SELECT target_id, sqlc.arg(credential_digest), sqlc.arg(expires_at)
FROM target
ON CONFLICT (user_id) DO UPDATE
SET credential_digest = EXCLUDED.credential_digest, expires_at = EXCLUDED.expires_at
RETURNING user_id;

-- name: FindSecretReset :one
SELECT user_id, expires_at
FROM secret_resets
WHERE credential_digest = sqlc.arg(credential_digest) AND expires_at > sqlc.arg(now)::timestamptz;

-- name: ConsumeSecretReset :one
-- 使用済みにすることは、行の削除で表す。同じ資格での完了が、同時に行われた場合、後の DELETE は、
-- 先のトランザクションの確定を待ち、行がないことを得る(SC-05)。
DELETE FROM secret_resets
WHERE credential_digest = sqlc.arg(credential_digest) AND expires_at > sqlc.arg(now)::timestamptz
RETURNING user_id, expires_at;

-- name: DeleteUserSecretResets :exec
DELETE FROM secret_resets
WHERE user_id = $1;

-- name: DeleteExpiredSecretResets :exec
DELETE FROM secret_resets
WHERE expires_at <= sqlc.arg(now)::timestamptz;
