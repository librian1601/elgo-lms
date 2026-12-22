-- SMTP mailer settings, self-registration by email, and the approval queue.
--
-- smtp_settings and auth_settings hold exactly one row each (their primary key
-- can only be 1), owned by modules/iam. password_encrypted is sealed with
-- AES-256-GCM (platform/secretbox) under a key derived from JWT_SECRET: it is
-- never stored in plain text and never leaves the server.
--
-- users gains the two conditions a self-registered account must meet before it
-- can sign in: a confirmed email address (email_verified_at) and, when the site
-- asks for it, the approval of an administrator (approval_status). Accounts
-- that existed before, and those an administrator or a CSV import creates, meet
-- both from the start.

-- +goose Up
CREATE TABLE smtp_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    host TEXT NOT NULL DEFAULT '',
    port INT NOT NULL DEFAULT 587 CHECK (port >= 1 AND port <= 65535),
    encryption TEXT NOT NULL DEFAULT 'starttls' CHECK (encryption IN ('starttls', 'tls', 'none')),
    username TEXT NOT NULL DEFAULT '',
    password_encrypted BYTEA,
    from_name TEXT NOT NULL DEFAULT '',
    from_address TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO smtp_settings (id, enabled) VALUES (1, FALSE);

CREATE TABLE auth_settings (
    id SMALLINT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    registration_mode TEXT NOT NULL DEFAULT 'closed'
        CHECK (registration_mode IN ('closed', 'open', 'approval')),
    -- Lower-case domains that may register; empty allows every domain.
    allowed_email_domains TEXT[] NOT NULL DEFAULT '{}',
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO auth_settings (id, registration_mode) VALUES (1, 'closed');

ALTER TABLE users
    ADD COLUMN email_verified_at TIMESTAMPTZ,
    ADD COLUMN approval_status TEXT NOT NULL DEFAULT 'approved',
    ADD COLUMN approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN approved_at TIMESTAMPTZ,
    ADD COLUMN rejection_reason TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT users_approval_status_check
        CHECK (approval_status IN ('approved', 'pending', 'rejected')),
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('manual', 'nologin', 'email'));

-- No account that could sign in before is locked out.
UPDATE users SET email_verified_at = created_at WHERE email_verified_at IS NULL;

-- The approval queue, and its count on every page of the user list.
CREATE INDEX idx_users_pending_approval
    ON users (approval_status, created_at)
    WHERE deleted_at IS NULL AND approval_status = 'pending';

-- Index the foreign key so deleting a user never scans users.
CREATE INDEX idx_users_approved_by
    ON users (approved_by)
    WHERE approved_by IS NOT NULL;

CREATE TABLE email_verification_tokens (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- SHA-256 of the 32 random bytes in the emailed link, in hex.
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_email_verification_tokens_user
    ON email_verification_tokens (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS email_verification_tokens;

-- The earlier schema knows neither condition, so an account that does not meet
-- them would be able to sign in: it is suspended instead.
UPDATE users
SET suspended = TRUE, updated_at = NOW()
WHERE NOT suspended AND (approval_status <> 'approved' OR email_verified_at IS NULL);

UPDATE users SET auth_method = 'manual', updated_at = NOW() WHERE auth_method = 'email';

DROP INDEX IF EXISTS idx_users_approved_by;
DROP INDEX IF EXISTS idx_users_pending_approval;

ALTER TABLE users
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('manual', 'nologin')),
    DROP CONSTRAINT users_approval_status_check,
    DROP COLUMN rejection_reason,
    DROP COLUMN approved_at,
    DROP COLUMN approved_by,
    DROP COLUMN approval_status,
    DROP COLUMN email_verified_at;

DROP TABLE IF EXISTS auth_settings;
DROP TABLE IF EXISTS smtp_settings;
