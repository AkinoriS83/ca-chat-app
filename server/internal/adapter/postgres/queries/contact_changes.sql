-- name: UpsertContactChange :exec
-- 同じ利用者の、以前の申し込みを置き換える(SC-18)。
INSERT INTO contact_changes (user_id, new_contact, credential_digest, expires_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE
SET new_contact = EXCLUDED.new_contact, credential_digest = EXCLUDED.credential_digest, expires_at = EXCLUDED.expires_at;

-- name: DeleteUserContactChange :exec
DELETE FROM contact_changes
WHERE user_id = $1;

-- name: ConsumeContactChange :one
-- 資格の要約と、利用者が、ともに一致し、期限の前である行を、使用済みにする(行を削除する。ADR-045)。
-- 別の利用者の申し込みによる資格は、当たる行がない場合と、同じ結果になる(SC-D7)。
DELETE FROM contact_changes
WHERE credential_digest = sqlc.arg(credential_digest)
  AND user_id = sqlc.arg(user_id)
  AND expires_at > sqlc.arg(now)::timestamptz
RETURNING user_id, new_contact, expires_at;

-- name: DeleteExpiredContactChanges :exec
-- 期限を過ぎた申し込みを、新しい連絡先とともに消す(SC-30)。
DELETE FROM contact_changes
WHERE expires_at <= sqlc.arg(now)::timestamptz;
