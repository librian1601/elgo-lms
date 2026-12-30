-- Queries owned by modules/iam: users, user_profiles, interest_tags,
-- user_interests, refresh_tokens, email_verification_tokens, roles,
-- capabilities, role_capabilities, role_assignments, smtp_settings,
-- auth_settings and user_oauth_identities.

-- name: GetUserByID :one
SELECT id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at
FROM users
WHERE id = @id AND deleted_at IS NULL;

-- name: GetUserByLogin :one
-- Usernames cannot contain '@', and usernames and emails are unique among
-- accounts that are not deleted, so at most one row matches. A deleted
-- account never does, even when a later account took its username or email.
SELECT id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at
FROM users
WHERE (LOWER(email) = LOWER(@login::text) OR LOWER(username) = LOWER(@login::text))
  AND deleted_at IS NULL;

-- name: LockUserByID :one
-- Serializes every change to a user's sessions until the transaction ends.
SELECT id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at
FROM users
WHERE id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: ListUsers :many
SELECT id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at
FROM users
WHERE deleted_at IS NULL
  AND (
      @search_pattern::text = ''
      OR email ILIKE @search_pattern::text
      OR username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
  )
  AND (@approval_status::text = '' OR approval_status = @approval_status::text)
ORDER BY created_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountUsers :one
SELECT COUNT(*)
FROM users
WHERE deleted_at IS NULL
  AND (
      @search_pattern::text = ''
      OR email ILIKE @search_pattern::text
      OR username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
  )
  AND (@approval_status::text = '' OR approval_status = @approval_status::text);

-- name: CountPendingApprovals :one
SELECT COUNT(*)
FROM users
WHERE deleted_at IS NULL AND approval_status = 'pending';

-- name: CreateUser :one
-- full_name and is_active are derived by the database.
INSERT INTO users (
    id, email, username, first_name, last_name, password_hash, auth_method,
    suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
    email_verified_at, approval_status
)
VALUES (
    @id, @email, @username, @first_name, @last_name, @password_hash, @auth_method,
    @suspended, @force_password_change, @email_visibility, @avatar_storage_key, @avatar_description,
    @email_verified_at, @approval_status
)
RETURNING id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at;

-- name: UpdateUser :one
UPDATE users
SET email = @email,
    first_name = @first_name,
    last_name = @last_name,
    password_hash = @password_hash,
    auth_method = @auth_method,
    suspended = @suspended,
    force_password_change = @force_password_change,
    email_visibility = @email_visibility,
    avatar_storage_key = @avatar_storage_key,
    avatar_description = @avatar_description,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at;

-- name: MarkUserEmailVerified :one
UPDATE users
SET email_verified_at = COALESCE(email_verified_at, @verified_at::timestamptz), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at;

-- name: SetUserApproval :one
UPDATE users
SET approval_status = @approval_status,
    approved_by = @approved_by,
    approved_at = @approved_at,
    rejection_reason = @rejection_reason,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, email, username, first_name, last_name, full_name, password_hash, auth_method,
       suspended, force_password_change, email_visibility, avatar_storage_key, avatar_description,
       email_verified_at, approval_status, approved_by, approved_at, rejection_reason,
       created_at, updated_at;

-- name: DeleteUnverifiedUser :execrows
-- Takes back a registration whose verification email could not be sent, so that
-- its username and email are free for another try.
DELETE FROM users
WHERE id = @id AND email_verified_at IS NULL AND auth_method = 'email';

-- name: CreateEmailVerificationToken :exec
INSERT INTO email_verification_tokens (id, user_id, token_hash, expires_at)
VALUES (@id, @user_id, @token_hash, @expires_at);

-- name: UseEmailVerificationToken :one
-- Checks and spends the token in one statement: of two requests with the same
-- token, the second waits for the first and then matches no row.
UPDATE email_verification_tokens
SET used_at = @now::timestamptz
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > @now::timestamptz
RETURNING user_id;

-- name: CancelEmailVerificationTokens :exec
UPDATE email_verification_tokens
SET used_at = NOW()
WHERE user_id = @user_id AND used_at IS NULL;

-- name: CreatePasswordResetToken :exec
INSERT INTO password_reset_tokens (id, user_id, token_hash, expires_at)
VALUES (@id, @user_id, @token_hash, @expires_at);

-- name: UsePasswordResetToken :one
-- Atomically verifies and consumes a single-use password reset token so
-- concurrent requests with the same token cannot both succeed.
UPDATE password_reset_tokens
SET used_at = @now::timestamptz
WHERE token_hash = @token_hash AND used_at IS NULL AND expires_at > @now::timestamptz
RETURNING user_id;

-- name: CancelPasswordResetTokens :exec
UPDATE password_reset_tokens
SET used_at = NOW()
WHERE user_id = @user_id AND used_at IS NULL;

-- name: AvatarInUse :one
-- Whether a picture belongs to an account that is not deleted.
SELECT EXISTS (
    SELECT 1 FROM users WHERE avatar_storage_key = @storage_key AND deleted_at IS NULL
) AS in_use;

-- name: SoftDeleteUser :execrows
UPDATE users
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- name: CreateRefreshToken :exec
INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, user_agent, ip_address, expires_at)
VALUES (@id, @user_id, @family_id, @token_hash, @user_agent, @ip_address, @expires_at);

-- name: GetRefreshTokenByHash :one
SELECT id, user_id, family_id, expires_at, revoked_at, replaced_by_id
FROM refresh_tokens
WHERE token_hash = @token_hash;

-- name: GetSessionState :one
-- Run on every authenticated request. A session is a token family; rotation
-- leaves it exactly one unrevoked token, and ending it leaves none. No row means
-- the session has ended, or its user may no longer sign in.
SELECT u.force_password_change
FROM refresh_tokens rt
JOIN users u ON u.id = rt.user_id
    AND NOT u.suspended
    AND u.auth_method <> 'nologin'
    AND u.approval_status = 'approved'
    AND u.email_verified_at IS NOT NULL
    AND u.deleted_at IS NULL
WHERE rt.family_id = @family_id
  AND rt.user_id = @user_id
  AND rt.revoked_at IS NULL
  AND rt.expires_at > @now::timestamptz
LIMIT 1;

-- name: MarkRefreshTokenReplaced :exec
UPDATE refresh_tokens
SET revoked_at = NOW(), replaced_by_id = @replaced_by_id
WHERE id = @id;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE family_id = @family_id AND revoked_at IS NULL;

-- name: RevokeUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE user_id = @user_id AND revoked_at IS NULL;

-- name: ListRoles :many
SELECT id, slug, name, description, is_system
FROM roles
ORDER BY slug;

-- name: GetRoleBySlug :one
SELECT id, slug, name, description, is_system
FROM roles
WHERE slug = @slug;

-- name: CreateRoleAssignment :one
INSERT INTO role_assignments (id, user_id, role_id, context_type, context_id)
VALUES (@id, @user_id, @role_id, @context_type, @context_id)
RETURNING created_at;

-- name: GetRoleAssignment :one
SELECT ra.id, ra.user_id, ra.role_id, r.slug AS role_slug, r.name AS role_name,
       ra.context_type, ra.context_id, ra.created_at
FROM role_assignments ra
JOIN roles r ON r.id = ra.role_id
WHERE ra.id = @id;

-- name: ListUserRoleAssignments :many
SELECT ra.id, ra.user_id, ra.role_id, r.slug AS role_slug, r.name AS role_name,
       ra.context_type, ra.context_id, ra.created_at
FROM role_assignments ra
JOIN roles r ON r.id = ra.role_id
WHERE ra.user_id = @user_id
ORDER BY ra.created_at, ra.id;

-- name: DeleteRoleAssignment :execrows
DELETE FROM role_assignments
WHERE id = @id;

-- name: ListUserSystemCapabilities :many
SELECT DISTINCT c.key
FROM role_assignments ra
JOIN role_capabilities rc ON rc.role_id = ra.role_id
JOIN capabilities c ON c.id = rc.capability_id
WHERE ra.user_id = @user_id AND ra.context_type = 'system'
ORDER BY c.key;

-- name: ListUserCapabilityScopes :many
-- The contexts in which a user holds a capability. Suspended and deleted users
-- hold none.
SELECT DISTINCT ra.context_type, ra.context_id
FROM role_assignments ra
JOIN users u ON u.id = ra.user_id AND NOT u.suspended AND u.deleted_at IS NULL
JOIN role_capabilities rc ON rc.role_id = ra.role_id
JOIN capabilities c ON c.id = rc.capability_id
WHERE ra.user_id = @user_id AND c.key = @capability;

-- name: ListUserSummaries :many
SELECT id, email, username, full_name, is_active, email_visibility, avatar_storage_key
FROM users
WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

-- name: SearchActiveUserSummaries :many
-- Searches active (non-suspended, non-deleted) accounts outside exclude_ids.
-- Registrations that are not verified and approved yet are not offered.
-- When see_all_emails is false, email matching is restricted to accounts that
-- opted into public email visibility ('everyone') or the viewer's own account,
-- preventing email-enumeration probing.
SELECT id, email, username, full_name, is_active, email_visibility, avatar_storage_key
FROM users
WHERE deleted_at IS NULL
  AND NOT suspended
  AND approval_status = 'approved'
  AND email_verified_at IS NOT NULL
  AND NOT (id = ANY(@exclude_ids::uuid[]))
  AND (
      username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
      OR (
          (@see_all_emails::boolean OR email_visibility = 'everyone' OR id = @viewer_id)
          AND email ILIKE @search_pattern::text
      )
  )
ORDER BY full_name ASC, username ASC, id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountActiveUserSummaries :one
SELECT COUNT(*)
FROM users
WHERE deleted_at IS NULL
  AND NOT suspended
  AND approval_status = 'approved'
  AND email_verified_at IS NOT NULL
  AND NOT (id = ANY(@exclude_ids::uuid[]))
  AND (
      username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
      OR (
          (@see_all_emails::boolean OR email_visibility = 'everyone' OR id = @viewer_id)
          AND email ILIKE @search_pattern::text
      )
  );

-- name: SearchUserSummariesInSet :many
-- Paginated search restricted to a known set of user IDs (e.g. cohort members).
SELECT id, email, username, full_name, is_active, email_visibility, avatar_storage_key
FROM users
WHERE id = ANY(@ids::uuid[])
  AND deleted_at IS NULL
  AND (
      @search_pattern::text = ''
      OR username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
      OR (
          (@see_all_emails::boolean OR email_visibility = 'everyone' OR id = @viewer_id)
          AND email ILIKE @search_pattern::text
      )
  )
ORDER BY full_name ASC, username ASC, id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountUserSummariesInSet :one
SELECT COUNT(*)
FROM users
WHERE id = ANY(@ids::uuid[])
  AND deleted_at IS NULL
  AND (
      @search_pattern::text = ''
      OR username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
      OR (
          (@see_all_emails::boolean OR email_visibility = 'everyone' OR id = @viewer_id)
          AND email ILIKE @search_pattern::text
      )
  );

-- name: GrantScopedRole :execrows
-- Idempotent. Not for the system context, which has its own unique index.
INSERT INTO role_assignments (id, user_id, role_id, context_type, context_id)
SELECT @id, @user_id, r.id, @context_type, @context_id::uuid
FROM roles r
WHERE r.slug = @role_slug
ON CONFLICT (user_id, role_id, context_type, context_id) WHERE context_type <> 'system' DO NOTHING;

-- name: RevokeScopedRole :execrows
DELETE FROM role_assignments ra
USING roles r
WHERE r.id = ra.role_id
  AND r.slug = @role_slug
  AND ra.user_id = @user_id
  AND ra.context_type = @context_type
  AND ra.context_id = @context_id::uuid;

-- name: SystemAdminExists :one
-- Whether any account, even a deactivated or deleted one, holds system_admin in
-- the system context: the web installer refuses to touch such a database.
SELECT EXISTS (
    SELECT 1
    FROM role_assignments ra
    JOIN roles r ON r.id = ra.role_id
    WHERE r.slug = 'system_admin' AND ra.context_type = 'system'
) AS installed;

-- name: LockInstallation :exec
-- Serializes the creation of the first administrator, across servers sharing
-- the database, until the transaction ends. The key spells "elgo-ins".
SELECT pg_advisory_xact_lock(7308330022516387443);

-- name: GetUserProfile :one
SELECT city, country, timezone, preferred_language, description,
       first_name_phonetic, last_name_phonetic, middle_name, alternate_name,
       id_number, institution, department, phone, mobile_phone, address
FROM user_profiles
WHERE user_id = @user_id;

-- name: GetUserPreferredLanguage :one
SELECT preferred_language
FROM user_profiles
WHERE user_id = @user_id;

-- name: UpsertUserProfile :exec
INSERT INTO user_profiles (
    user_id, city, country, timezone, preferred_language, description,
    first_name_phonetic, last_name_phonetic, middle_name, alternate_name,
    id_number, institution, department, phone, mobile_phone, address
)
VALUES (
    @user_id, @city, @country, @timezone, @preferred_language, @description,
    @first_name_phonetic, @last_name_phonetic, @middle_name, @alternate_name,
    @id_number, @institution, @department, @phone, @mobile_phone, @address
)
ON CONFLICT (user_id) DO UPDATE
SET city = EXCLUDED.city,
    country = EXCLUDED.country,
    timezone = EXCLUDED.timezone,
    preferred_language = EXCLUDED.preferred_language,
    description = EXCLUDED.description,
    first_name_phonetic = EXCLUDED.first_name_phonetic,
    last_name_phonetic = EXCLUDED.last_name_phonetic,
    middle_name = EXCLUDED.middle_name,
    alternate_name = EXCLUDED.alternate_name,
    id_number = EXCLUDED.id_number,
    institution = EXCLUDED.institution,
    department = EXCLUDED.department,
    phone = EXCLUDED.phone,
    mobile_phone = EXCLUDED.mobile_phone,
    address = EXCLUDED.address,
    updated_at = NOW();

-- name: ListUserInterests :many
SELECT t.name
FROM user_interests ui
JOIN interest_tags t ON t.id = ui.tag_id
WHERE ui.user_id = @user_id
ORDER BY ui.position;

-- name: DeleteUserInterests :exec
DELETE FROM user_interests
WHERE user_id = @user_id;

-- name: EnsureInterestTag :one
-- Returns the tag spelled like name in any case, creating it if needed. The
-- no-op update locks an existing tag, so the id stays valid until commit.
INSERT INTO interest_tags (id, name)
VALUES (@id, @name)
ON CONFLICT (name_key) DO UPDATE SET name = interest_tags.name
RETURNING id;

-- name: AddUserInterest :exec
INSERT INTO user_interests (user_id, tag_id, position)
VALUES (@user_id, @tag_id, @position);

-- name: SearchInterestTags :many
-- Tags that some account still lists, for autocomplete. The pattern escapes
-- LIKE wildcards and ends in %.
SELECT t.name
FROM interest_tags t
WHERE t.name_key LIKE @prefix_pattern::text
  AND EXISTS (SELECT 1 FROM user_interests ui WHERE ui.tag_id = t.id)
ORDER BY t.name_key
LIMIT @max_results;

-- name: ListExistingUsernames :many
-- Lower-cased usernames held by accounts that are not deleted: a deleted
-- account frees its username (uq_users_username_active).
SELECT LOWER(username)::text AS username
FROM users
WHERE LOWER(username) = ANY(@usernames::text[]) AND deleted_at IS NULL;

-- name: ListExistingEmailsLower :many
-- Held by accounts that are not deleted: a deleted account frees its email
-- (uq_users_email_lower_active).
SELECT LOWER(email)::text AS email
FROM users
WHERE LOWER(email) = ANY(@emails_lower::text[]) AND deleted_at IS NULL;

-- name: BulkCreateUsers :many
-- Inserts a batch of imported users in one round trip. ON CONFLICT DO NOTHING
-- skips any row that raced against a concurrent create on username or email,
-- returning only the IDs that were actually inserted. The administrator vouches
-- for the addresses; approval_status defaults to approved.
INSERT INTO users (
    id, email, username, first_name, last_name, password_hash,
    auth_method, suspended, force_password_change, email_visibility, email_verified_at
)
SELECT
    unnest(@ids::uuid[]),
    unnest(@emails::text[]),
    unnest(@usernames::text[]),
    unnest(@first_names::text[]),
    unnest(@last_names::text[]),
    unnest(@password_hashes::text[]),
    'manual',
    FALSE,
    unnest(@force_password_changes::boolean[]),
    'course_participants',
    NOW()
ON CONFLICT DO NOTHING
RETURNING id;

-- name: BulkCreateSystemRoleAssignments :exec
-- Assigns system-context roles for a batch of newly imported users.
INSERT INTO role_assignments (id, user_id, role_id, context_type, context_id)
SELECT
    unnest(@ids::uuid[]),
    unnest(@user_ids::uuid[]),
    unnest(@role_ids::uuid[]),
    'system',
    NULL
ON CONFLICT (user_id, role_id) WHERE context_type = 'system' DO NOTHING;

-- name: ListReferencedAvatarStorageKeys :many
SELECT avatar_storage_key::text AS storage_key
FROM users
WHERE avatar_storage_key IS NOT NULL;

-- Recycle bin -----------------------------------------------------------------
-- For modules/trash, through iam.Repository. Unlike every query above, these
-- read and change deleted accounts. A restored account keeps the sessions it
-- lost on deletion revoked.

-- name: ListDeletedUsers :many
-- email_taken and username_taken: a live account now holds the name, so the
-- account cannot come back as it was.
SELECT u.id, u.email, u.username, u.full_name, u.deleted_at::timestamptz AS deleted_at,
       EXISTS (
           SELECT 1 FROM users o WHERE o.deleted_at IS NULL AND LOWER(o.email) = LOWER(u.email)
       )::boolean AS email_taken,
       EXISTS (
           SELECT 1 FROM users o WHERE o.deleted_at IS NULL AND LOWER(o.username) = LOWER(u.username)
       )::boolean AS username_taken
FROM users u
WHERE u.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR u.email ILIKE @search_pattern::text
      OR u.username ILIKE @search_pattern::text
      OR u.full_name ILIKE @search_pattern::text
  )
ORDER BY u.deleted_at DESC, u.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountDeletedUsers :one
SELECT COUNT(*)
FROM users u
WHERE u.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR u.email ILIKE @search_pattern::text
      OR u.username ILIKE @search_pattern::text
      OR u.full_name ILIKE @search_pattern::text
  );

-- name: ListUsersDeletedBefore :many
-- Oldest first, the order purges go in.
SELECT id
FROM users
WHERE deleted_at IS NOT NULL AND deleted_at < @before::timestamptz
ORDER BY deleted_at, id
LIMIT @page_limit;

-- name: LockDeletedUser :one
SELECT id, email, username
FROM users
WHERE id = @id AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: UserNamesTaken :one
SELECT
    EXISTS (
        SELECT 1 FROM users o
        WHERE o.deleted_at IS NULL AND o.id <> @id::uuid AND LOWER(o.email) = LOWER(@email::text)
    )::boolean AS email_taken,
    EXISTS (
        SELECT 1 FROM users o
        WHERE o.deleted_at IS NULL AND o.id <> @id::uuid AND LOWER(o.username) = LOWER(@username::text)
    )::boolean AS username_taken;

-- name: RestoreUser :execrows
UPDATE users
SET deleted_at = NULL, updated_at = NOW()
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: PurgeUser :execrows
-- Fails with a foreign key violation while courses, activities, course media or
-- bank questions still name the account as their author (ON DELETE RESTRICT).
DELETE FROM users
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListUserAvatarFiles :many
SELECT id, avatar_storage_key::text AS storage_key
FROM users
WHERE id = ANY(@ids::uuid[]) AND avatar_storage_key IS NOT NULL;

-- Settings --------------------------------------------------------------------
-- One row each, made by migration 00031.

-- name: GetSMTPSettings :one
SELECT enabled, host, port, encryption, username, password_encrypted, from_name, from_address, updated_at
FROM smtp_settings
WHERE id = 1;

-- name: LockSMTPSettings :one
SELECT enabled, host, port, encryption, username, password_encrypted, from_name, from_address, updated_at
FROM smtp_settings
WHERE id = 1
FOR UPDATE;

-- name: UpdateSMTPSettings :one
UPDATE smtp_settings
SET enabled = @enabled,
    host = @host,
    port = @port,
    encryption = @encryption,
    username = @username,
    password_encrypted = @password_encrypted,
    from_name = @from_name,
    from_address = @from_address,
    updated_at = NOW()
WHERE id = 1
RETURNING enabled, host, port, encryption, username, password_encrypted, from_name, from_address, updated_at;

-- name: GetAuthSettings :one
SELECT registration_mode, allowed_email_domains,
       google_oauth_enabled, google_client_id, google_client_secret_encrypted,
       oidc_enabled, oidc_display_name, oidc_issuer_url, oidc_client_id,
       oidc_client_secret_encrypted, oidc_scopes,
       ldap_enabled, ldap_display_name, ldap_host, ldap_port, ldap_encryption,
       ldap_bind_dn, ldap_bind_password_encrypted, ldap_base_dn, ldap_user_filter,
       ldap_attr_id, ldap_attr_username, ldap_attr_email, ldap_attr_first_name,
       ldap_attr_last_name, ldap_tls_skip_verify,
       cas_enabled, cas_display_name, cas_base_url, cas_version,
       cas_attr_email, cas_attr_first_name, cas_attr_last_name, cas_email_domain_fallback,
       updated_at
FROM auth_settings
WHERE id = 1;

-- name: LockAuthSettings :one
SELECT registration_mode, allowed_email_domains,
       google_oauth_enabled, google_client_id, google_client_secret_encrypted,
       oidc_enabled, oidc_display_name, oidc_issuer_url, oidc_client_id,
       oidc_client_secret_encrypted, oidc_scopes,
       ldap_enabled, ldap_display_name, ldap_host, ldap_port, ldap_encryption,
       ldap_bind_dn, ldap_bind_password_encrypted, ldap_base_dn, ldap_user_filter,
       ldap_attr_id, ldap_attr_username, ldap_attr_email, ldap_attr_first_name,
       ldap_attr_last_name, ldap_tls_skip_verify,
       cas_enabled, cas_display_name, cas_base_url, cas_version,
       cas_attr_email, cas_attr_first_name, cas_attr_last_name, cas_email_domain_fallback,
       updated_at
FROM auth_settings
WHERE id = 1
FOR UPDATE;

-- name: UpdateAuthSettings :one
UPDATE auth_settings
SET registration_mode = @registration_mode,
    allowed_email_domains = @allowed_email_domains::text[],
    google_oauth_enabled = @google_oauth_enabled,
    google_client_id = @google_client_id,
    google_client_secret_encrypted = @google_client_secret_encrypted,
    oidc_enabled = @oidc_enabled,
    oidc_display_name = @oidc_display_name,
    oidc_issuer_url = @oidc_issuer_url,
    oidc_client_id = @oidc_client_id,
    oidc_client_secret_encrypted = @oidc_client_secret_encrypted,
    oidc_scopes = @oidc_scopes,
    ldap_enabled = @ldap_enabled,
    ldap_display_name = @ldap_display_name,
    ldap_host = @ldap_host,
    ldap_port = @ldap_port,
    ldap_encryption = @ldap_encryption,
    ldap_bind_dn = @ldap_bind_dn,
    ldap_bind_password_encrypted = @ldap_bind_password_encrypted,
    ldap_base_dn = @ldap_base_dn,
    ldap_user_filter = @ldap_user_filter,
    ldap_attr_id = @ldap_attr_id,
    ldap_attr_username = @ldap_attr_username,
    ldap_attr_email = @ldap_attr_email,
    ldap_attr_first_name = @ldap_attr_first_name,
    ldap_attr_last_name = @ldap_attr_last_name,
    ldap_tls_skip_verify = @ldap_tls_skip_verify,
    cas_enabled = @cas_enabled,
    cas_display_name = @cas_display_name,
    cas_base_url = @cas_base_url,
    cas_version = @cas_version,
    cas_attr_email = @cas_attr_email,
    cas_attr_first_name = @cas_attr_first_name,
    cas_attr_last_name = @cas_attr_last_name,
    cas_email_domain_fallback = @cas_email_domain_fallback,
    updated_at = NOW()
WHERE id = 1
RETURNING registration_mode, allowed_email_domains,
       google_oauth_enabled, google_client_id, google_client_secret_encrypted,
       oidc_enabled, oidc_display_name, oidc_issuer_url, oidc_client_id,
       oidc_client_secret_encrypted, oidc_scopes,
       ldap_enabled, ldap_display_name, ldap_host, ldap_port, ldap_encryption,
       ldap_bind_dn, ldap_bind_password_encrypted, ldap_base_dn, ldap_user_filter,
       ldap_attr_id, ldap_attr_username, ldap_attr_email, ldap_attr_first_name,
       ldap_attr_last_name, ldap_tls_skip_verify,
       cas_enabled, cas_display_name, cas_base_url, cas_version,
       cas_attr_email, cas_attr_first_name, cas_attr_last_name, cas_email_domain_fallback,
       updated_at;

-- name: GetOAuthIdentityUserID :one
-- The account a provider's user belongs to. One whose account was deleted
-- belongs to nobody, until the account is restored.
SELECT i.user_id
FROM user_oauth_identities i
JOIN users u ON u.id = i.user_id AND u.deleted_at IS NULL
WHERE i.provider = @provider AND i.provider_subject = @provider_subject;

-- name: LinkOAuthIdentity :execrows
-- Changes no row when the provider's user belongs to another account that is not
-- deleted; from a deleted account it is taken over. An account that is linked to
-- another user of the provider already violates uq_user_oauth_identities_user.
INSERT INTO user_oauth_identities (id, user_id, provider, provider_subject, provider_email)
VALUES (@id, @user_id, @provider, @provider_subject, @provider_email)
ON CONFLICT (provider, provider_subject) DO UPDATE
SET user_id = EXCLUDED.user_id, provider_email = EXCLUDED.provider_email, updated_at = NOW()
WHERE user_oauth_identities.user_id = EXCLUDED.user_id
   OR EXISTS (
       SELECT 1 FROM users u
       WHERE u.id = user_oauth_identities.user_id AND u.deleted_at IS NOT NULL
   );

-- name: UpdateOAuthIdentityEmail :exec
-- Keeps the address the provider last reported, for administrators to see.
UPDATE user_oauth_identities
SET provider_email = @provider_email, updated_at = NOW()
WHERE provider = @provider AND provider_subject = @provider_subject AND provider_email <> @provider_email;

-- name: UserHasOAuthIdentity :one
SELECT EXISTS (
    SELECT 1 FROM user_oauth_identities WHERE user_id = @user_id AND provider = @provider
) AS linked;

-- Notifications & Calendar ----------------------------------------------------

-- name: ListActiveUserIDsForNotifications :many
-- Active, non-suspended, approved users eligible for site-wide announcements.
SELECT id
FROM users
WHERE deleted_at IS NULL
  AND is_active = TRUE
  AND suspended = FALSE
  AND approval_status = 'approved'
ORDER BY id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountPeopleByRole :one
-- For the public home page. Whoever teaches one course and learns in another
-- counts as both. Accounts that cannot sign in do not count.
SELECT COUNT(DISTINCT u.id) FILTER (WHERE r.slug = 'student') AS students,
       COUNT(DISTINCT u.id) FILTER (WHERE r.slug = 'teacher') AS instructors
FROM role_assignments ra
JOIN roles r ON r.id = ra.role_id AND r.slug IN ('student', 'teacher')
JOIN users u ON u.id = ra.user_id
WHERE u.deleted_at IS NULL
  AND NOT u.suspended
  AND u.approval_status = 'approved';
