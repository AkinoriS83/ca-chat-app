-- +goose Up
-- 秘密の再設定の申し込みと、連絡先の変更の申し込み(ADR-045)。どちらも、利用者ごとに、1つだけを持つ。
-- 申し込んだ日時、送信元、表示言語は、持たない(PRV-1、ML-20)。資格そのものは、保管せず、要約(SHA-256)だけを
-- 保管して、要約で引く(ADR-014)。

-- 再設定の申し込みは、連絡先を持たない。連絡先を置き換えると、以前の連絡先は、利用者の行からだけ消える(SC-21)。
CREATE TABLE secret_resets (
    user_id           uuid PRIMARY KEY REFERENCES users (id),
    credential_digest bytea       NOT NULL,
    expires_at        timestamptz NOT NULL,
    CONSTRAINT secret_resets_credential_digest_key UNIQUE (credential_digest)
);

-- 新しい連絡先は、揃えた後の値を保管する。一意性の制約は、置かない(同じ連絡先への申し込みを、複数の利用者が持てる。
-- SC-17)。連絡先の一意性は、置き換えの時点で、users_contact_key が保つ(ADR-044)。
CREATE TABLE contact_changes (
    user_id           uuid PRIMARY KEY REFERENCES users (id),
    new_contact       text        NOT NULL,
    credential_digest bytea       NOT NULL,
    expires_at        timestamptz NOT NULL,
    CONSTRAINT contact_changes_credential_digest_key UNIQUE (credential_digest)
);

-- 利用者から、ログイン状態を引いて無効にする(ADR-044)。
CREATE INDEX sessions_user_id_idx ON sessions (user_id);

-- +goose Down
DROP INDEX sessions_user_id_idx;
DROP TABLE contact_changes;
DROP TABLE secret_resets;
