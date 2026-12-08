-- +goose Up
CREATE TABLE activities (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    section_id UUID NOT NULL REFERENCES course_sections(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('resource', 'page', 'assignment', 'quiz')),
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    is_visible BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_activities_section_position_active
    ON activities (section_id, position)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_activities_course_active
    ON activities (course_id)
    WHERE deleted_at IS NULL;

-- Sections are hard deleted, and the cascade also has to find soft deleted rows.
CREATE INDEX idx_activities_section_id
    ON activities (section_id);

CREATE INDEX idx_activities_created_by
    ON activities (created_by);

CREATE TABLE activity_resources (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    resource_type TEXT NOT NULL CHECK (resource_type IN ('file', 'url')),
    external_url TEXT,
    storage_key TEXT,
    file_name TEXT,
    mime_type TEXT,
    file_size BIGINT CHECK (file_size IS NULL OR file_size >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_activity_resources_shape CHECK (
        (resource_type = 'url'
            AND external_url IS NOT NULL
            AND num_nonnulls(storage_key, file_name, mime_type, file_size) = 0)
        OR
        (resource_type = 'file'
            AND external_url IS NULL
            AND num_nonnulls(storage_key, file_name, mime_type, file_size) = 4)
    )
);

CREATE TABLE activity_pages (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    content_format TEXT NOT NULL DEFAULT 'markdown' CHECK (content_format IN ('markdown', 'html')),
    body TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS activity_pages;
DROP TABLE IF EXISTS activity_resources;
DROP TABLE IF EXISTS activities;
