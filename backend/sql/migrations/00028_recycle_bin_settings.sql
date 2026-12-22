-- Recycle bin of modules/trash: its retention setting, and indexes that find
-- soft-deleted rows by age.
--
-- trash_settings holds exactly one row (its primary key can only be TRUE), owned
-- by modules/trash. trash_retention_days is how many days a deleted course,
-- section, activity, category or account stays in the recycle bin before the
-- background worker purges it for good. 0, the default, never purges on its
-- own: until an administrator chooses a period, only they empty the bin.
--
-- The partial indexes cover only deleted rows, so they stay small, and serve
-- the recycle bin listing (newest first) and the purge of rows deleted before
-- a cutoff (oldest first).
--
-- activities.course_id had an index of live rows only; purging a course (its
-- cascade, and the files the recycle bin collects first) also has to find the
-- deleted activities, so it gains a full one.

-- +goose Up
CREATE TABLE trash_settings (
    id BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (id),
    trash_retention_days INT NOT NULL DEFAULT 0
        CHECK (trash_retention_days >= 0 AND trash_retention_days <= 3650),
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index the foreign key so deleting a user never scans trash_settings.
CREATE INDEX idx_trash_settings_updated_by
    ON trash_settings (updated_by)
    WHERE updated_by IS NOT NULL;

INSERT INTO trash_settings (id) VALUES (TRUE);

CREATE INDEX idx_categories_deleted_at
    ON categories (deleted_at, id)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX idx_courses_deleted_at
    ON courses (deleted_at, id)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX idx_course_sections_deleted_at
    ON course_sections (deleted_at, id)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX idx_activities_deleted_at
    ON activities (deleted_at, id)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX idx_users_deleted_at
    ON users (deleted_at, id)
    WHERE deleted_at IS NOT NULL;

CREATE INDEX idx_activities_course_id
    ON activities (course_id);

-- +goose Down
DROP INDEX IF EXISTS idx_activities_course_id;
DROP INDEX IF EXISTS idx_users_deleted_at;
DROP INDEX IF EXISTS idx_activities_deleted_at;
DROP INDEX IF EXISTS idx_course_sections_deleted_at;
DROP INDEX IF EXISTS idx_courses_deleted_at;
DROP INDEX IF EXISTS idx_categories_deleted_at;
DROP TABLE IF EXISTS trash_settings;
