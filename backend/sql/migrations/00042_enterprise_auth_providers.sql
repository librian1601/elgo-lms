-- Enterprise authentication providers: Generic OIDC, LDAP / Active Directory,
-- and CAS 2.0 / 3.0.
--
-- users.auth_method gains 'oidc', 'ldap', and 'cas'; user_oauth_identities
-- gains the matching provider values so external identity links stay unified.
-- auth_settings holds the single-row site configuration; oidc_client_secret and
-- ldap_bind_password are sealed at rest with platform/secretbox (AES-256-GCM)
-- and never returned in API responses or written to logs.

-- +goose Up
ALTER TABLE users
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check
        CHECK (auth_method IN ('manual', 'nologin', 'email', 'oauth2', 'oidc', 'ldap', 'cas'));

ALTER TABLE user_oauth_identities
    DROP CONSTRAINT user_oauth_identities_provider_check,
    ADD CONSTRAINT user_oauth_identities_provider_check
        CHECK (provider IN ('google', 'oidc', 'ldap', 'cas'));

ALTER TABLE auth_settings
    ADD COLUMN oidc_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN oidc_display_name TEXT NOT NULL DEFAULT 'Single Sign-On (OIDC)',
    ADD COLUMN oidc_issuer_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN oidc_client_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN oidc_client_secret_encrypted BYTEA,
    ADD COLUMN oidc_scopes TEXT NOT NULL DEFAULT 'openid email profile',

    ADD COLUMN ldap_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN ldap_display_name TEXT NOT NULL DEFAULT 'LDAP / Active Directory',
    ADD COLUMN ldap_host TEXT NOT NULL DEFAULT '',
    ADD COLUMN ldap_port INT NOT NULL DEFAULT 636 CHECK (ldap_port >= 1 AND ldap_port <= 65535),
    ADD COLUMN ldap_encryption TEXT NOT NULL DEFAULT 'ldaps' CHECK (ldap_encryption IN ('ldaps', 'starttls', 'none')),
    ADD COLUMN ldap_bind_dn TEXT NOT NULL DEFAULT '',
    ADD COLUMN ldap_bind_password_encrypted BYTEA,
    ADD COLUMN ldap_base_dn TEXT NOT NULL DEFAULT '',
    ADD COLUMN ldap_user_filter TEXT NOT NULL DEFAULT '(&(objectClass=person)(|(uid={{username}})(mail={{username}})(sAMAccountName={{username}})))',
    ADD COLUMN ldap_attr_id TEXT NOT NULL DEFAULT 'entryUUID',
    ADD COLUMN ldap_attr_username TEXT NOT NULL DEFAULT 'uid',
    ADD COLUMN ldap_attr_email TEXT NOT NULL DEFAULT 'mail',
    ADD COLUMN ldap_attr_first_name TEXT NOT NULL DEFAULT 'givenName',
    ADD COLUMN ldap_attr_last_name TEXT NOT NULL DEFAULT 'sn',
    ADD COLUMN ldap_tls_skip_verify BOOLEAN NOT NULL DEFAULT FALSE,

    ADD COLUMN cas_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN cas_display_name TEXT NOT NULL DEFAULT 'CAS SSO',
    ADD COLUMN cas_base_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN cas_version TEXT NOT NULL DEFAULT '3.0' CHECK (cas_version IN ('2.0', '3.0')),
    ADD COLUMN cas_attr_email TEXT NOT NULL DEFAULT 'mail',
    ADD COLUMN cas_attr_first_name TEXT NOT NULL DEFAULT 'givenName',
    ADD COLUMN cas_attr_last_name TEXT NOT NULL DEFAULT 'sn',
    ADD COLUMN cas_email_domain_fallback TEXT NOT NULL DEFAULT '';

-- +goose Down
DELETE FROM user_oauth_identities WHERE provider IN ('oidc', 'ldap', 'cas');

ALTER TABLE user_oauth_identities
    DROP CONSTRAINT user_oauth_identities_provider_check,
    ADD CONSTRAINT user_oauth_identities_provider_check CHECK (provider IN ('google'));

-- Provisioned enterprise accounts hold an unknown random password hash, so as
-- manual accounts they stay locked until an administrator sets one.
UPDATE users
SET auth_method = 'manual', updated_at = NOW()
WHERE auth_method IN ('oidc', 'ldap', 'cas');

ALTER TABLE users
    DROP CONSTRAINT users_auth_method_check,
    ADD CONSTRAINT users_auth_method_check
        CHECK (auth_method IN ('manual', 'nologin', 'email', 'oauth2'));

ALTER TABLE auth_settings
    DROP COLUMN IF EXISTS cas_email_domain_fallback,
    DROP COLUMN IF EXISTS cas_attr_last_name,
    DROP COLUMN IF EXISTS cas_attr_first_name,
    DROP COLUMN IF EXISTS cas_attr_email,
    DROP COLUMN IF EXISTS cas_version,
    DROP COLUMN IF EXISTS cas_base_url,
    DROP COLUMN IF EXISTS cas_display_name,
    DROP COLUMN IF EXISTS cas_enabled,
    DROP COLUMN IF EXISTS ldap_tls_skip_verify,
    DROP COLUMN IF EXISTS ldap_attr_last_name,
    DROP COLUMN IF EXISTS ldap_attr_first_name,
    DROP COLUMN IF EXISTS ldap_attr_email,
    DROP COLUMN IF EXISTS ldap_attr_username,
    DROP COLUMN IF EXISTS ldap_attr_id,
    DROP COLUMN IF EXISTS ldap_user_filter,
    DROP COLUMN IF EXISTS ldap_base_dn,
    DROP COLUMN IF EXISTS ldap_bind_password_encrypted,
    DROP COLUMN IF EXISTS ldap_bind_dn,
    DROP COLUMN IF EXISTS ldap_encryption,
    DROP COLUMN IF EXISTS ldap_port,
    DROP COLUMN IF EXISTS ldap_host,
    DROP COLUMN IF EXISTS ldap_display_name,
    DROP COLUMN IF EXISTS ldap_enabled,
    DROP COLUMN IF EXISTS oidc_scopes,
    DROP COLUMN IF EXISTS oidc_client_secret_encrypted,
    DROP COLUMN IF EXISTS oidc_client_id,
    DROP COLUMN IF EXISTS oidc_issuer_url,
    DROP COLUMN IF EXISTS oidc_display_name,
    DROP COLUMN IF EXISTS oidc_enabled;
