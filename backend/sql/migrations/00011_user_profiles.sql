-- M6A-03: richer accounts and profiles.
--
-- users gains split names, an authentication method, suspension, a forced
-- password change, email visibility and a picture. full_name and is_active stay,
-- for the code and the modules that read them, but are now derived columns:
-- full_name from the split names and is_active from suspended, so they can never
-- disagree with what they are derived from.

-- +goose Up
ALTER TABLE users
    ADD COLUMN first_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN last_name TEXT NOT NULL DEFAULT '',
    ADD COLUMN auth_method TEXT NOT NULL DEFAULT 'manual',
    ADD COLUMN suspended BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN force_password_change BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN email_visibility TEXT NOT NULL DEFAULT 'course_participants',
    ADD COLUMN avatar_storage_key TEXT,
    ADD COLUMN avatar_description TEXT,
    ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('manual', 'nologin')),
    ADD CONSTRAINT users_email_visibility_check
        CHECK (email_visibility IN ('course_participants', 'hidden', 'everyone'));

-- The first word is the first name and the rest the last name, which a
-- one-word name leaves empty.
UPDATE users
SET first_name = COALESCE(substring(btrim(full_name) FROM '^\S+'), ''),
    last_name = COALESCE(substring(btrim(full_name) FROM '^\S+\s+(.*)$'), ''),
    suspended = NOT is_active;

ALTER TABLE users
    ALTER COLUMN first_name DROP DEFAULT,
    ALTER COLUMN last_name DROP DEFAULT,
    DROP COLUMN full_name,
    DROP COLUMN is_active;

ALTER TABLE users
    ADD COLUMN full_name TEXT NOT NULL
        GENERATED ALWAYS AS (btrim(first_name || ' ' || last_name)) STORED,
    ADD COLUMN is_active BOOLEAN NOT NULL GENERATED ALWAYS AS (NOT suspended) STORED;

-- Each stored picture belongs to one account; the picture route looks it up.
CREATE UNIQUE INDEX uq_users_avatar_storage_key ON users (avatar_storage_key)
    WHERE avatar_storage_key IS NOT NULL;

-- One row per user, written the first time the profile is saved; a user
-- without one has the column defaults.
CREATE TABLE user_profiles (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    city TEXT NOT NULL DEFAULT '',
    -- ISO 3166-1 alpha-2, or empty.
    country TEXT NOT NULL DEFAULT '' CHECK (country = '' OR country ~ '^[A-Z]{2}$'),
    -- An IANA time zone name; the application checks it against its database.
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    preferred_language TEXT NOT NULL DEFAULT 'id' CHECK (preferred_language IN ('id', 'en')),
    -- Sanitized HTML (platform/sanitize).
    description TEXT NOT NULL DEFAULT '',
    first_name_phonetic TEXT NOT NULL DEFAULT '',
    last_name_phonetic TEXT NOT NULL DEFAULT '',
    middle_name TEXT NOT NULL DEFAULT '',
    alternate_name TEXT NOT NULL DEFAULT '',
    id_number TEXT NOT NULL DEFAULT '',
    institution TEXT NOT NULL DEFAULT '',
    department TEXT NOT NULL DEFAULT '',
    phone TEXT NOT NULL DEFAULT '',
    mobile_phone TEXT NOT NULL DEFAULT '',
    address TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Interest tags are shared by every user, so that one user's tags are offered
-- to the next as they type. name keeps the spelling first entered; name_key,
-- its lower case, makes "Biology" and "biology" one tag.
CREATE TABLE interest_tags (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL GENERATED ALWAYS AS (lower(name)) STORED,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- text_pattern_ops also serves prefix matches for autocomplete.
CREATE UNIQUE INDEX uq_interest_tags_name_key ON interest_tags (name_key text_pattern_ops);

CREATE TABLE user_interests (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES interest_tags(id) ON DELETE CASCADE,
    -- The order in which the user listed them.
    position SMALLINT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, tag_id)
);

CREATE INDEX idx_user_interests_tag_id ON user_interests (tag_id);

-- +goose Down
DROP TABLE user_interests;
DROP TABLE interest_tags;
DROP TABLE user_profiles;

-- Turn the derived columns back into ordinary ones, keeping their values.
ALTER TABLE users
    ALTER COLUMN full_name DROP EXPRESSION,
    ALTER COLUMN is_active DROP EXPRESSION;

ALTER TABLE users
    ALTER COLUMN is_active SET DEFAULT TRUE,
    DROP CONSTRAINT users_email_visibility_check,
    DROP CONSTRAINT users_auth_method_check,
    DROP COLUMN avatar_description,
    DROP COLUMN avatar_storage_key,
    DROP COLUMN email_visibility,
    DROP COLUMN force_password_change,
    DROP COLUMN suspended,
    DROP COLUMN auth_method,
    DROP COLUMN last_name,
    DROP COLUMN first_name;
