-- Signing in with Google (OAuth 2 authorization code flow with PKCE).
--
-- auth_settings gains the OAuth client of the site. The client secret is sealed
-- with AES-256-GCM (platform/secretbox) under a key derived from JWT_SECRET,
-- like smtp_settings.password_encrypted: it is never stored in plain text and
-- never leaves the server.
--
-- user_oauth_identities ties an account to its account at a provider. The key is
-- provider_subject, the permanent "sub" claim: provider_email is what the
-- provider last reported, may change, and never identifies anyone.

-- +goose Up
ALTER TABLE auth_settings
    ADD COLUMN google_oauth_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN google_client_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN google_client_secret_encrypted BYTEA;

ALTER TABLE users
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('manual', 'nologin', 'email', 'oauth2'));

CREATE TABLE user_oauth_identities (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('google')),
    provider_subject TEXT NOT NULL CHECK (provider_subject <> ''),
    provider_email TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_user_oauth_identities_subject UNIQUE (provider, provider_subject),
    CONSTRAINT uq_user_oauth_identities_user UNIQUE (user_id, provider)
);

CREATE INDEX idx_user_oauth_identities_user ON user_oauth_identities (user_id);

-- +goose Down
DROP TABLE IF EXISTS user_oauth_identities;

-- These accounts have a random password that nobody knows, so as manual
-- accounts they stay closed until an administrator sets one.
UPDATE users SET auth_method = 'manual', updated_at = NOW() WHERE auth_method = 'oauth2';

ALTER TABLE users
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check CHECK (auth_method IN ('manual', 'nologin', 'email'));

ALTER TABLE auth_settings
    DROP COLUMN IF EXISTS google_client_secret_encrypted,
    DROP COLUMN IF EXISTS google_client_id,
    DROP COLUMN IF EXISTS google_oauth_enabled;
