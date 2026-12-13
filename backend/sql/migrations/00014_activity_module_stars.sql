-- M6B-02: per-user starred activity & resource modules for the Activity Chooser.

-- +goose Up
CREATE TABLE user_starred_activity_modules (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    module_type TEXT NOT NULL CHECK (module_type <> ''),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, module_type)
);

-- Primary key (user_id, module_type) serves per-user lookups and
-- users(id) ON DELETE CASCADE; this index serves lookups by module_type.
CREATE INDEX idx_user_starred_activity_modules_module_type
    ON user_starred_activity_modules (module_type);

-- +goose Down
DROP TABLE IF EXISTS user_starred_activity_modules;
