-- 動作検証のデータを用意する(ADR-033。手順は、README.md「動作検証のデータを用意する」)。scripts/seed-dev-data.sh が、1つのトランザクションで実行する。
-- 指定は、psql の変数(pair_a、pair_b、owner)で受ける。足りない分だけを書く。
--
-- 保管先の形(表、項目)と、連番と日時の規則を、保管先の adapter(server/internal/adapter/postgres)とは別に、
-- ここでも知る。マイグレーションと、追記の問い合わせを変えたときは、ここも直す。
--
-- 連番と日時の規則(サーバーが追記するときと、同じ):
--   - メッセージを加える会話の行は、先にロックする(ADR-010)。連番は、その会話の、最大の連番の続きとする。
--   - 送信の日時は、会話の中で、連番の順に新しくなる値とし、既にあるメッセージより後、実行の時点以前にする。
--   - 会話の行の、最後のメッセージの連番と日時を、最後に書いたメッセージの値に揃える(ADR-031)。

-- psql の変数は、DO の本体の中では、置き換えられない。一時的な表を通して渡す。
CREATE TEMP TABLE seed_args ON COMMIT DROP AS
SELECT :'pair_a'::text AS pair_a, :'pair_b'::text AS pair_b, :'owner'::text AS owner;

DO $seed$
DECLARE
    -- PAIR の2人の会話に、満たすまで加えるメッセージの数(最初の1回分と、2回の遡る取得で、最も古いメッセージに達する)。
    pair_messages constant int := 120;
    -- スクリプトが作る、相手になるだけの利用者の数と、OWNER との会話の数(一覧の1回分の30件を超える)。
    peer_count constant int := 35;
    -- 保管する形式(ADR-015)として読めるが、秘密から計算していない値(ソルトと出力が、すべて0のバイト列)。
    -- どの秘密とも照合が成り立たず、この利用者では、ログインできない。
    unusable_secret constant text := '$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA';

    args seed_args%ROWTYPE;
    run_at timestamptz := clock_timestamp();
    user_a uuid;
    user_b uuid;
    owner_id uuid;
    peer_id uuid;
    peer_handle text;
    peer_contact text;
    existing_contact text;
    conv uuid;
    last_seq bigint;
    last_at timestamptz;
    missing int;
    base timestamptz;
    i int;
BEGIN
    SELECT * INTO args FROM seed_args;

    SELECT id INTO user_a FROM users WHERE lower(handle) = lower(args.pair_a);
    SELECT id INTO user_b FROM users WHERE lower(handle) = lower(args.pair_b);
    SELECT id INTO owner_id FROM users WHERE lower(handle) = lower(args.owner);
    IF user_a IS NULL OR user_b IS NULL OR owner_id IS NULL THEN
        RAISE EXCEPTION 'seed-dev-data: PAIR と OWNER の利用者を、先に、アプリの登録の操作で作ってください';
    END IF;

    -- PAIR の2人の会話と、件数を満たすメッセージ。
    INSERT INTO conversations (user_low, user_high)
    VALUES (least(user_a, user_b), greatest(user_a, user_b))
    ON CONFLICT (user_low, user_high) DO NOTHING;
    SELECT id INTO conv FROM conversations
    WHERE user_low = least(user_a, user_b) AND user_high = greatest(user_a, user_b)
    FOR UPDATE;
    SELECT max(seq), max(sent_at) INTO last_seq, last_at FROM messages WHERE conversation_id = conv;
    last_seq := coalesce(last_seq, 0);
    missing := pair_messages - last_seq;
    IF missing > 0 THEN
        -- 既にあるメッセージより後、実行の時点以前に、等しい間隔で並べる。
        base := coalesce(last_at, run_at - missing * interval '1 second');
        FOR i IN 1..missing LOOP
            INSERT INTO messages (conversation_id, seq, sender_id, send_id, body, sent_at)
            VALUES (
                conv,
                last_seq + i,
                CASE WHEN (last_seq + i) % 2 = 1 THEN user_a ELSE user_b END,
                gen_random_uuid(),
                'seed message ' || lpad((last_seq + i)::text, 3, '0'),
                base + (run_at - base) * i / missing
            );
        END LOOP;
        UPDATE conversations SET last_message_seq = last_seq + missing, last_message_at = run_at WHERE id = conv;
    END IF;

    -- スクリプトが作る利用者と、OWNER との会話。
    FOR i IN 1..peer_count LOOP
        peer_handle := 'seed_peer_' || lpad(i::text, 2, '0');
        peer_contact := 'seed-peer-' || lpad(i::text, 2, '0') || '@seed.invalid';

        SELECT id, contact INTO peer_id, existing_contact FROM users WHERE lower(handle) = lower(peer_handle);
        IF peer_id IS NULL THEN
            INSERT INTO users (contact, handle, display_name, secret_hash)
            VALUES (peer_contact, peer_handle, 'Seed Peer ' || lpad(i::text, 2, '0'), unusable_secret)
            RETURNING id INTO peer_id;
        ELSIF existing_contact <> peer_contact THEN
            RAISE EXCEPTION 'seed-dev-data: 識別名 % の利用者が、別の連絡先で居ます', peer_handle;
        END IF;
        IF peer_id = owner_id THEN
            RAISE EXCEPTION 'seed-dev-data: OWNER には、スクリプトが作る利用者でない利用者を指定してください';
        END IF;

        INSERT INTO conversations (user_low, user_high)
        VALUES (least(owner_id, peer_id), greatest(owner_id, peer_id))
        ON CONFLICT (user_low, user_high) DO NOTHING;
        SELECT id INTO conv FROM conversations
        WHERE user_low = least(owner_id, peer_id) AND user_high = greatest(owner_id, peer_id)
        FOR UPDATE;
        IF NOT EXISTS (SELECT 1 FROM messages WHERE conversation_id = conv) THEN
            -- 相手からのメッセージを、1通入れる。日時は、会話ごとに、1分ずつ過去へずらす(一覧の並びを、画面で確かめるため)。
            INSERT INTO messages (conversation_id, seq, sender_id, send_id, body, sent_at)
            VALUES (conv, 1, peer_id, gen_random_uuid(), 'seed message from ' || peer_handle, run_at - i * interval '1 minute');
            UPDATE conversations SET last_message_seq = 1, last_message_at = run_at - i * interval '1 minute' WHERE id = conv;
        END IF;
    END LOOP;
END
$seed$;
