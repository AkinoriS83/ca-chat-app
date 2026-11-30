-- 動作検証のデータを除く(ADR-033。手順は、README.md「動作検証のデータを用意する」)。scripts/seed-dev-data.sh が、1つのトランザクションで実行する。
-- 除くのは、スクリプトが作った利用者(連絡先の末尾が @seed.invalid で、識別名が seed_peer_ で始まる利用者)が参加する
-- 会話の、メッセージ、会話、その利用者である。PAIR の2人の会話に加えたメッセージは、除かない(連番に、欠番が生じる)。

CREATE TEMP TABLE seed_users ON COMMIT DROP AS
SELECT id FROM users WHERE contact LIKE '%@seed.invalid' AND handle LIKE 'seed\_peer\_%';

DO $clean$
BEGIN
    -- 画面から登録して、ログインした利用者は、除かない。
    IF EXISTS (SELECT 1 FROM sessions WHERE user_id IN (SELECT id FROM seed_users)) THEN
        RAISE EXCEPTION 'seed-dev-data: 除く対象の利用者が、ログイン状態を持っています。何も除きません';
    END IF;
END
$clean$;

CREATE TEMP TABLE seed_conversations ON COMMIT DROP AS
SELECT id FROM conversations
WHERE user_low IN (SELECT id FROM seed_users) OR user_high IN (SELECT id FROM seed_users);

DELETE FROM messages WHERE conversation_id IN (SELECT id FROM seed_conversations);
DELETE FROM conversations WHERE id IN (SELECT id FROM seed_conversations);
DELETE FROM users WHERE id IN (SELECT id FROM seed_users);
