-- name: AppendMessage :one
-- 連番は、会話の行のロック(LockConversation)を得た後に、その会話の最大の連番に1を足して付ける。
-- 送信の日時は、同じ文の clock_timestamp() とする(ADR-010)。
INSERT INTO messages (conversation_id, seq, sender_id, send_id, body, sent_at)
SELECT
    sqlc.arg(conversation_id)::uuid,
    COALESCE(MAX(seq), 0) + 1,
    sqlc.arg(sender_id)::uuid,
    sqlc.arg(send_id)::uuid,
    sqlc.arg(body)::text,
    clock_timestamp()
FROM messages
WHERE conversation_id = sqlc.arg(conversation_id)::uuid
RETURNING seq, sent_at;

-- name: ListLatestMessages :many
-- 会話の、最新のメッセージから、新しい順に、件数までを読む。主キーの索引(会話、連番)を、後ろから読む。
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE conversation_id = $1
ORDER BY seq DESC
LIMIT $2;

-- name: ListMessagesBefore :many
-- 会話の、指定した連番より前のメッセージを、新しい順に、件数までを読む。
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE conversation_id = $1 AND seq < $2
ORDER BY seq DESC
LIMIT $3;

-- name: FindMessageBySend :one
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE sender_id = $1 AND send_id = $2;

-- name: ListMessagesAfter :many
-- 会話の、指定した連番より後のメッセージを、古い順に、件数までを読む(切断からの復帰)。
-- 主キーの索引(会話、連番)を、前から読む。
SELECT conversation_id, seq, sender_id, send_id, body, sent_at
FROM messages
WHERE conversation_id = $1 AND seq > $2
ORDER BY seq ASC
LIMIT $3;
