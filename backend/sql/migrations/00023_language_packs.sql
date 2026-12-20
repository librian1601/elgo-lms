-- Dynamic Language Packs: store runtime UI translation bundles in PostgreSQL
-- (synchronized across Standalone, Load Balancer, and Kubernetes via Redis
-- cache) and relax static ('id', 'en') locale CHECK constraints on user
-- profiles and courses so active custom BCP-47 language packs are accepted.

-- +goose Up

CREATE TABLE language_packs (
    code        TEXT        PRIMARY KEY CHECK (code ~ '^[a-z]{2,3}(-[a-z0-9]{2,4})?$'),
    name        TEXT        NOT NULL,
    native_name TEXT        NOT NULL,
    bcp47       TEXT        NOT NULL,
    dir         TEXT        NOT NULL DEFAULT 'ltr' CHECK (dir IN ('ltr', 'rtl')),
    is_enabled  BOOLEAN     NOT NULL DEFAULT TRUE,
    messages    JSONB       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(messages) = 'object'),
    key_count   INT         NOT NULL DEFAULT 0 CHECK (key_count >= 0),
    version     INT         NOT NULL DEFAULT 1 CHECK (version >= 1),
    metadata    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    updated_by  UUID        REFERENCES users(id) ON DELETE SET NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Public site boot (GET /api/v1/site) only lists enabled packs in code order.
CREATE INDEX idx_language_packs_enabled_code
    ON language_packs (code)
    WHERE is_enabled = TRUE;

-- Allow any valid lowercase BCP-47 code in user_profiles.preferred_language;
-- active-language validation is enforced in the IAM service layer.
ALTER TABLE user_profiles
    DROP CONSTRAINT IF EXISTS user_profiles_preferred_language_check,
    ADD CONSTRAINT chk_user_profiles_preferred_language
        CHECK (preferred_language ~ '^[a-z]{2,3}(-[a-z0-9]{2,4})?$');

-- Allow empty string or any valid lowercase BCP-47 code in courses.force_language;
-- active-language validation is enforced in the course service layer.
ALTER TABLE courses
    DROP CONSTRAINT IF EXISTS chk_courses_force_language,
    ADD CONSTRAINT chk_courses_force_language
        CHECK (force_language = '' OR force_language ~ '^[a-z]{2,3}(-[a-z0-9]{2,4})?$');

-- +goose Down

UPDATE courses
SET force_language = ''
WHERE force_language NOT IN ('', 'id', 'en');

ALTER TABLE courses
    DROP CONSTRAINT IF EXISTS chk_courses_force_language,
    ADD CONSTRAINT chk_courses_force_language
        CHECK (force_language IN ('', 'id', 'en'));

UPDATE user_profiles
SET preferred_language = 'id'
WHERE preferred_language NOT IN ('id', 'en');

ALTER TABLE user_profiles
    DROP CONSTRAINT IF EXISTS chk_user_profiles_preferred_language,
    ADD CONSTRAINT user_profiles_preferred_language_check
        CHECK (preferred_language IN ('id', 'en'));

DROP TABLE IF EXISTS language_packs;
