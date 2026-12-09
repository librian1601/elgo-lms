-- +goose NO TRANSACTION
-- +goose Up
-- IsSessionActive runs on every authenticated request and looks for the one
-- unrevoked token of a session's family. Each refresh leaves a revoked token
-- behind, so with idx_refresh_tokens_family_id the check re-read every token
-- the session ever had: a day of 15-minute refreshes made it 97 heap blocks
-- and 0.54 ms per request. This index holds only unrevoked tokens, so the check
-- reads one (0.07 ms, 6 buffers; docs/LOADTEST_M4.md).
--
-- It replaces idx_refresh_tokens_family_id: every query on family_id also
-- requires revoked_at IS NULL (IsSessionActive, RevokeRefreshTokenFamily).
-- CONCURRENTLY keeps logins and refreshes running while it is built.
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_refresh_tokens_family_active
    ON refresh_tokens (family_id)
    WHERE revoked_at IS NULL;

DROP INDEX CONCURRENTLY IF EXISTS idx_refresh_tokens_family_id;

-- +goose Down
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_refresh_tokens_family_id
    ON refresh_tokens (family_id);

DROP INDEX CONCURRENTLY IF EXISTS idx_refresh_tokens_family_active;
