-- +goose Up
-- 会話ごとの、最後のメッセージの連番と日時(ADR-031)。メッセージの追記と、同じトランザクションで改める。
-- 値がない行は、メッセージのない(成立していない)会話であり、一覧には、現れない(D-3)。
ALTER TABLE conversations
    ADD COLUMN last_message_seq bigint,
    ADD COLUMN last_message_at  timestamptz,
    ADD CONSTRAINT conversations_last_message_pair
        CHECK ((last_message_seq IS NULL) = (last_message_at IS NULL));

UPDATE conversations c
SET last_message_seq = m.seq, last_message_at = m.sent_at
FROM messages m
WHERE m.conversation_id = c.id
  AND m.seq = (SELECT max(seq) FROM messages WHERE conversation_id = c.id);

-- 利用者ごとに、最後のメッセージの日時と、会話の識別子の順に並んだ索引。1on1会話は、2人を、2つの項目に持つため、
-- 項目ごとに置く。一覧は、新しい順に読むため、後ろから読む。
CREATE INDEX conversations_user_low_recent  ON conversations (user_low,  last_message_at, id);
CREATE INDEX conversations_user_high_recent ON conversations (user_high, last_message_at, id);

-- +goose Down
DROP INDEX conversations_user_high_recent;
DROP INDEX conversations_user_low_recent;
ALTER TABLE conversations
    DROP CONSTRAINT conversations_last_message_pair,
    DROP COLUMN last_message_at,
    DROP COLUMN last_message_seq;
