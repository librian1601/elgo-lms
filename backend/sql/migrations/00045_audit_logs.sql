-- M7-09: Immutable admin audit log (modules/audit).
--
-- audit_logs holds one row per high-impact action of a member of staff: who did
-- it, to what, from where, and a structured description without any secret.
--
-- actor_id deliberately has no foreign key. ON DELETE CASCADE would erase the
-- trail of a purged account, ON DELETE SET NULL is an UPDATE, which the trigger
-- below refuses, and the default would keep the account from being purged. The
-- name and email of the actor are therefore copied into the row.
--
-- The table is append-only for every client of the database: triggers refuse
-- UPDATE, DELETE and TRUNCATE. Only the owner of the table can lift that, by
-- dropping the triggers.

-- +goose Up
CREATE TABLE audit_logs (
    id            UUID PRIMARY KEY,
    actor_id      UUID,
    actor_email   TEXT NOT NULL DEFAULT '',
    actor_name    TEXT NOT NULL DEFAULT '',
    action        TEXT NOT NULL CHECK (action <> ''),
    resource_type TEXT NOT NULL CHECK (resource_type <> ''),
    resource_id   TEXT NOT NULL DEFAULT '',
    context_type  TEXT NOT NULL DEFAULT 'system',
    context_id    UUID,
    ip_address    TEXT NOT NULL DEFAULT '',
    user_agent    TEXT NOT NULL DEFAULT '',
    request_id    TEXT NOT NULL DEFAULT '',
    summary       TEXT NOT NULL DEFAULT '',
    details       JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(details) = 'object'),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_created ON audit_logs (created_at DESC, id DESC);
CREATE INDEX idx_audit_logs_action ON audit_logs (action, created_at DESC);
CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_id, created_at DESC);
CREATE INDEX idx_audit_logs_resource ON audit_logs (resource_type, resource_id, created_at DESC);

-- +goose StatementBegin
CREATE FUNCTION audit_logs_refuse_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only and cannot be modified or deleted';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER trg_audit_logs_append_only
BEFORE UPDATE OR DELETE ON audit_logs
FOR EACH ROW EXECUTE FUNCTION audit_logs_refuse_change();

-- Row triggers do not fire for TRUNCATE.
CREATE TRIGGER trg_audit_logs_no_truncate
BEFORE TRUNCATE ON audit_logs
FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_refuse_change();

-- +goose Down
DROP TRIGGER IF EXISTS trg_audit_logs_no_truncate ON audit_logs;
DROP TRIGGER IF EXISTS trg_audit_logs_append_only ON audit_logs;
DROP TABLE IF EXISTS audit_logs;
DROP FUNCTION IF EXISTS audit_logs_refuse_change();
