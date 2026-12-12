-- Queries owned by modules/iam: users, refresh_tokens, roles, capabilities,
-- role_capabilities and role_assignments.

-- name: GetUserByID :one
SELECT id, email, username, full_name, password_hash, is_active, created_at, updated_at
FROM users
WHERE id = @id AND deleted_at IS NULL;

-- name: GetUserByLogin :one
-- Usernames cannot contain '@', so at most one row matches.
SELECT id, email, username, full_name, password_hash, is_active, created_at, updated_at
FROM users
WHERE (LOWER(email) = LOWER(@login::text) OR username = LOWER(@login::text))
  AND deleted_at IS NULL;

-- name: LockUserByID :one
-- Serializes every change to a user's sessions until the transaction ends.
SELECT id, email, username, full_name, password_hash, is_active, created_at, updated_at
FROM users
WHERE id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: ListUsers :many
SELECT id, email, username, full_name, password_hash, is_active, created_at, updated_at
FROM users
WHERE deleted_at IS NULL
  AND (
      @search_pattern::text = ''
      OR email ILIKE @search_pattern::text
      OR username ILIKE @search_pattern::text
      OR full_name ILIKE @search_pattern::text
  )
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
  );

-- name: CreateUser :one
INSERT INTO users (id, email, username, full_name, password_hash, is_active)
VALUES (@id, @email, @username, @full_name, @password_hash, @is_active)
RETURNING id, email, username, full_name, password_hash, is_active, created_at, updated_at;

-- name: UpdateUser :one
UPDATE users
SET email = @email,
    full_name = @full_name,
    is_active = @is_active,
    password_hash = @password_hash,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, email, username, full_name, password_hash, is_active, created_at, updated_at;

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

-- name: IsSessionActive :one
-- Run on every authenticated request. A session is a token family; rotation
-- leaves it exactly one unrevoked token, and ending it leaves none.
SELECT EXISTS (
    SELECT 1
    FROM refresh_tokens rt
    JOIN users u ON u.id = rt.user_id AND u.is_active AND u.deleted_at IS NULL
    WHERE rt.family_id = @family_id
      AND rt.user_id = @user_id
      AND rt.revoked_at IS NULL
      AND rt.expires_at > @now::timestamptz
);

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
-- The contexts in which a user holds a capability. Inactive and deleted users
-- hold none.
SELECT DISTINCT ra.context_type, ra.context_id
FROM role_assignments ra
JOIN users u ON u.id = ra.user_id AND u.is_active AND u.deleted_at IS NULL
JOIN role_capabilities rc ON rc.role_id = ra.role_id
JOIN capabilities c ON c.id = rc.capability_id
WHERE ra.user_id = @user_id AND c.key = @capability;

-- name: ListUserSummaries :many
SELECT id, email, username, full_name, is_active
FROM users
WHERE id = ANY(@ids::uuid[]) AND deleted_at IS NULL;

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
