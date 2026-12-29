-- Queries owned by modules/calendar: personal ICS subscription feed tokens.
-- All calendar events are aggregated through narrow Go interfaces implemented
-- by the owning domain modules (course, activity, assignment, quiz, attendance,
-- site) — zero cross-module SQL joins.

-- name: GetCalendarFeedTokenByUser :one
SELECT user_id, token_hash, created_at, updated_at
FROM calendar_feed_tokens
WHERE user_id = @user_id;

-- name: UpsertCalendarFeedToken :one
INSERT INTO calendar_feed_tokens (user_id, token_hash, metadata, created_at, updated_at)
VALUES (@user_id, @token_hash, '{}'::jsonb, NOW(), NOW())
ON CONFLICT (user_id) DO UPDATE
SET token_hash = EXCLUDED.token_hash,
    updated_at = NOW()
RETURNING user_id, token_hash, created_at, updated_at;

-- name: DeleteCalendarFeedToken :execrows
DELETE FROM calendar_feed_tokens
WHERE user_id = @user_id;

-- name: GetCalendarFeedUserByTokenHash :one
SELECT user_id, created_at, updated_at
FROM calendar_feed_tokens
WHERE token_hash = @token_hash;
