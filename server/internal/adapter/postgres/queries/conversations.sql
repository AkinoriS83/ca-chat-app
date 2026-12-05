-- name: InsertConversationIfAbsent :exec
INSERT INTO conversations (user_low, user_high)
VALUES ($1, $2)
ON CONFLICT (user_low, user_high) DO NOTHING;

-- name: FindConversationID :one
SELECT id
FROM conversations
WHERE user_low = $1 AND user_high = $2;

-- name: LockConversation :one
SELECT id
FROM conversations
WHERE id = $1
FOR UPDATE;

-- name: TouchConversation :execrows
-- 追記したメッセージの連番と日時を、会話の行に写す(ADR-031)。AppendMessage と、同じトランザクションで呼ぶ。
UPDATE conversations SET last_message_seq = $2, last_message_at = $3 WHERE id = $1;

-- name: ListConversationsFromStart :many
-- 利用者が参加する、成立した会話を、最後のメッセージの日時が新しい順に、先頭から読む(ADR-031)。
-- 2つの読み取りの、それぞれを、索引の順に、打ち切ってから、合わせる。打ち切りを、合わせた後にだけ置くと、
-- 同じ結果を返すが、利用者が参加する会話の件数に比例する量を読む。
SELECT m.id, u.id AS peer_id, u.handle AS peer_handle, u.display_name AS peer_display_name,
       u.profile_revision AS peer_profile_revision, m.last_message_seq, m.last_message_at
FROM (
    (SELECT c.id, c.user_high AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_low = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
    UNION ALL
    (SELECT c.id, c.user_low AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_high = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
) AS m
JOIN users u ON u.id = m.peer_id
ORDER BY m.last_message_at DESC, m.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListConversationsAfter :many
-- ListConversationsFromStart に、位置(最後のメッセージの日時と、会話の識別子の組)より後ろの条件を加えたもの。
-- 位置の有無で、問い合わせを分けるのは、値に依らない実行計画でも、位置の条件を、索引の範囲にするためである。
SELECT m.id, u.id AS peer_id, u.handle AS peer_handle, u.display_name AS peer_display_name,
       u.profile_revision AS peer_profile_revision, m.last_message_seq, m.last_message_at
FROM (
    (SELECT c.id, c.user_high AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_low = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
       AND (c.last_message_at, c.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
    UNION ALL
    (SELECT c.id, c.user_low AS peer_id, c.last_message_seq, c.last_message_at
     FROM conversations c
     WHERE c.user_high = sqlc.arg(user_id)::uuid
       AND c.last_message_at IS NOT NULL
       AND (c.last_message_at, c.id) < (sqlc.arg(after_at)::timestamptz, sqlc.arg(after_id)::uuid)
     ORDER BY c.last_message_at DESC, c.id DESC
     LIMIT sqlc.arg(row_limit))
) AS m
JOIN users u ON u.id = m.peer_id
ORDER BY m.last_message_at DESC, m.id DESC
LIMIT sqlc.arg(row_limit);

-- name: ListDirectPeers :many
-- 利用者と、成立した会話を共有する利用者の、すべてを、その会話の識別子とともに読む(プレゼンスの一覧と、
-- 変化の宛先。ADR-041、ADR-048)。分割しない。順は、定めない。会話の一覧のための、2つの索引の、利用者ごとの範囲を読む。
SELECT p.conversation_id, u.id, u.handle, u.display_name, u.profile_revision
FROM (
    SELECT c.id AS conversation_id, c.user_high AS peer_id
    FROM conversations c
    WHERE c.user_low = sqlc.arg(user_id)::uuid
      AND c.last_message_at IS NOT NULL
    UNION ALL
    SELECT c.id AS conversation_id, c.user_low AS peer_id
    FROM conversations c
    WHERE c.user_high = sqlc.arg(user_id)::uuid
      AND c.last_message_at IS NOT NULL
) AS p
JOIN users u ON u.id = p.peer_id;

-- name: FindEstablishedConversation :one
-- 成立した会話(最後のメッセージの日時を持つ行)を、主キーで読む(識別子による指定。ADR-048)。
SELECT id, user_low, user_high
FROM conversations
WHERE id = $1
  AND last_message_at IS NOT NULL;
