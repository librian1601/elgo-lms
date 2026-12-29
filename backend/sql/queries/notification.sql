-- Queries owned by modules/notification: notifications and notification_preferences.
-- Recipient rosters, course/activity titles, user emails, and SMTP delivery all
-- cross narrow Go interfaces — zero cross-module SQL joins.

-- name: CreateNotification :one
INSERT INTO notifications (
    id, user_id, category, event_type, title, body, link_url, metadata, created_at
)
VALUES (
    @id, @user_id, @category, @event_type, @title, @body, @link_url, @metadata, @created_at
)
RETURNING id, user_id, category, event_type, title, body, link_url, metadata, read_at, created_at;

-- name: CreateNotificationsBatch :many
INSERT INTO notifications (
    id, user_id, category, event_type, title, body, link_url, metadata, created_at
)
SELECT
    unnest(@ids::uuid[]),
    unnest(@user_ids::uuid[]),
    @category::text,
    @event_type::text,
    @title::text,
    @body::text,
    @link_url::text,
    @metadata::jsonb,
    @created_at::timestamptz
RETURNING id, user_id, category, event_type, title, body, link_url, metadata, read_at, created_at;

-- name: ListNotifications :many
-- Keyset-paginated newest first using idx_notifications_user_created.
SELECT id, user_id, category, event_type, title, body, link_url, metadata, read_at, created_at
FROM notifications
WHERE user_id = @user_id
  AND (NOT @unread_only::bool OR read_at IS NULL)
  AND (@category::text = '' OR category = @category::text)
  AND (
      NOT @has_cursor::bool
      OR (created_at, id) < (@cursor_created_at::timestamptz, @cursor_id::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;

-- name: CountUnreadNotifications :one
-- Uses partial index idx_notifications_user_unread.
SELECT COUNT(*)::bigint
FROM notifications
WHERE user_id = @user_id AND read_at IS NULL;

-- name: CountUnreadNotificationsByUsers :many
SELECT user_id, COUNT(*)::bigint AS unread_count
FROM notifications
WHERE user_id = ANY(@user_ids::uuid[]) AND read_at IS NULL
GROUP BY user_id;

-- name: MarkNotificationRead :one
UPDATE notifications
SET read_at = COALESCE(read_at, NOW())
WHERE id = @id AND user_id = @user_id
RETURNING id, user_id, category, event_type, title, body, link_url, metadata, read_at, created_at;

-- name: MarkAllNotificationsRead :execrows
UPDATE notifications
SET read_at = NOW()
WHERE user_id = @user_id AND read_at IS NULL;

-- name: ListNotificationPreferences :many
SELECT user_id, category, in_app_enabled, email_enabled, updated_at
FROM notification_preferences
WHERE user_id = @user_id
ORDER BY category ASC;

-- name: ListNotificationPreferencesForUsers :many
SELECT user_id, category, in_app_enabled, email_enabled, updated_at
FROM notification_preferences
WHERE user_id = ANY(@user_ids::uuid[]) AND category = @category::text;

-- name: UpsertNotificationPreference :one
INSERT INTO notification_preferences (
    user_id, category, in_app_enabled, email_enabled, metadata, updated_at
)
VALUES (
    @user_id, @category, @in_app_enabled, @email_enabled, '{}'::jsonb, NOW()
)
ON CONFLICT (user_id, category) DO UPDATE
SET in_app_enabled = EXCLUDED.in_app_enabled,
    email_enabled  = EXCLUDED.email_enabled,
    updated_at     = NOW()
RETURNING user_id, category, in_app_enabled, email_enabled, updated_at;
