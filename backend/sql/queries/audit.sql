-- Queries owned by modules/audit: audit_logs. The table is append-only, so
-- there is nothing but an INSERT and reads. Names of actors are copied into the
-- row when it is written; no query joins another module's tables.

-- name: CreateAuditLog :exec
INSERT INTO audit_logs (
    id, actor_id, actor_email, actor_name, action, resource_type, resource_id,
    context_type, context_id, ip_address, user_agent, request_id, summary, details, created_at
)
VALUES (
    @id, @actor_id, @actor_email, @actor_name, @action, @resource_type, @resource_id,
    @context_type, @context_id, @ip_address, @user_agent, @request_id, @summary, @details, @created_at
);

-- name: ListAuditLogs :many
-- Keyset-paginated, newest first. An empty text filter and a NULL one match
-- everything. search_pattern is an escaped ILIKE pattern.
SELECT id, actor_id, actor_email, actor_name, action, resource_type, resource_id,
       context_type, context_id, ip_address, user_agent, request_id, summary, details, created_at
FROM audit_logs
WHERE (@action::text = '' OR action = @action::text)
  AND (@resource_type::text = '' OR resource_type = @resource_type::text)
  AND (sqlc.narg(actor_id)::uuid IS NULL OR actor_id = sqlc.narg(actor_id)::uuid)
  AND (sqlc.narg(created_from)::timestamptz IS NULL OR created_at >= sqlc.narg(created_from)::timestamptz)
  AND (sqlc.narg(created_before)::timestamptz IS NULL OR created_at < sqlc.narg(created_before)::timestamptz)
  AND (
      @search_pattern::text = ''
      OR summary ILIKE @search_pattern::text
      OR actor_name ILIKE @search_pattern::text
      OR actor_email ILIKE @search_pattern::text
      OR resource_id ILIKE @search_pattern::text
      OR ip_address ILIKE @search_pattern::text
      OR request_id ILIKE @search_pattern::text
  )
  AND (
      NOT @has_cursor::bool
      OR (created_at, id) < (@cursor_created_at::timestamptz, @cursor_id::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;
