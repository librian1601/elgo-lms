-- M7-07: Dynamic Academic Term settings (modules/site), personal ICS calendar
-- feed tokens (modules/calendar), and the Notification Center with per-category
-- delivery preferences (modules/notification).
--
-- site_settings holds exactly one row (PRIMARY KEY TRUE) owned by modules/site
-- for structured academic term fields, keeping institution_settings('site_settings')
-- intact for default_locale and backwards compatibility.
--
-- calendar_feed_tokens stores only the SHA-256 hex digest of a 32-byte random
-- token generated via crypto/rand, never the raw secret.
--
-- notifications uses UUIDv7 primary keys, keyset index (user_id, created_at DESC,
-- id DESC) for O(1) cursor pagination, and a partial unread index (user_id)
-- WHERE read_at IS NULL for fast bell badge counts.

-- +goose Up
CREATE TABLE site_settings (
    id                       BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    academic_term_name       TEXT NOT NULL DEFAULT '' CHECK (char_length(academic_term_name) <= 120),
    academic_term_start_date DATE,
    academic_term_end_date   DATE,
    academic_term_active     BOOLEAN NOT NULL DEFAULT TRUE,
    academic_term_visible    BOOLEAN NOT NULL DEFAULT TRUE,
    metadata                 JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_site_settings_term_dates CHECK (
        academic_term_start_date IS NULL
        OR academic_term_end_date IS NULL
        OR academic_term_end_date >= academic_term_start_date
    )
);

CREATE INDEX idx_site_settings_updated_by
    ON site_settings (updated_by)
    WHERE updated_by IS NOT NULL;

INSERT INTO site_settings (id) VALUES (TRUE);

CREATE TABLE calendar_feed_tokens (
    user_id    UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE CHECK (char_length(token_hash) = 64),
    metadata   JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE notifications (
    id         UUID PRIMARY KEY,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category   TEXT NOT NULL CHECK (category IN ('assignment', 'quiz', 'grade', 'announcement', 'enrollment', 'system')),
    event_type TEXT NOT NULL CHECK (btrim(event_type) <> ''),
    title      TEXT NOT NULL CHECK (btrim(title) <> ''),
    body       TEXT NOT NULL DEFAULT '',
    link_url   TEXT NOT NULL DEFAULT '',
    metadata   JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_notifications_user_created
    ON notifications (user_id, created_at DESC, id DESC);

CREATE INDEX idx_notifications_user_unread
    ON notifications (user_id)
    WHERE read_at IS NULL;

CREATE TABLE notification_preferences (
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    category       TEXT NOT NULL CHECK (category IN ('assignment', 'quiz', 'grade', 'announcement', 'enrollment', 'system')),
    in_app_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    email_enabled  BOOLEAN NOT NULL DEFAULT TRUE,
    metadata       JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, category)
);

-- +goose Down
DROP TABLE IF EXISTS notification_preferences;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS calendar_feed_tokens;
DROP TABLE IF EXISTS site_settings;
