-- +goose Up
-- プロフィールの番号(ADR-049)。1から始まり、保存が、識別名か表示名を変えるたびに、置き換えと同じ文で、1増やす。
-- 日時は、表さない。既存の行と、登録の完了で作る行は、既定値の 1 から始まる。
ALTER TABLE users
    ADD COLUMN profile_revision bigint NOT NULL DEFAULT 1,
    ADD CONSTRAINT users_profile_revision_positive CHECK (profile_revision > 0);

-- +goose Down
ALTER TABLE users
    DROP CONSTRAINT users_profile_revision_positive,
    DROP COLUMN profile_revision;
