-- M6B-03: Activity Wave 1A — Text and Media Area (text_media), Folder (folder),
-- Book (book), and safe inline Course Media (course_media).

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book'));

-- 1:1 sanitized HTML payload for inline Text and Media Area activities.
CREATE TABLE activity_text_media (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    content_html TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Multi-file entries owned by a Folder activity.
CREATE TABLE activity_folder_files (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    storage_key TEXT NOT NULL UNIQUE,
    original_filename TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_activity_folder_files_activity_position
    ON activity_folder_files (activity_id, position, id);

-- Structured chapters and sub-chapters owned by a Book activity.
CREATE TABLE activity_book_chapters (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    content_html TEXT NOT NULL DEFAULT '',
    is_subchapter BOOLEAN NOT NULL DEFAULT FALSE,
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    hidden BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_activity_book_chapters_activity_position
    ON activity_book_chapters (activity_id, position, id);

-- Safe raster inline images uploaded inside a course for RichTextEditor content
-- (served via /api/v1/course-media/{filename}).
CREATE TABLE course_media (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    filename TEXT NOT NULL UNIQUE,
    storage_key TEXT NOT NULL UNIQUE,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    width INT NOT NULL CHECK (width > 0),
    height INT NOT NULL CHECK (height > 0),
    uploaded_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_course_media_course_id
    ON course_media (course_id);

CREATE INDEX idx_course_media_uploaded_by
    ON course_media (uploaded_by);

-- +goose Down
DROP TABLE IF EXISTS course_media;
DROP TABLE IF EXISTS activity_book_chapters;
DROP TABLE IF EXISTS activity_folder_files;
DROP TABLE IF EXISTS activity_text_media;

DELETE FROM activities
WHERE kind IN ('text_media', 'folder', 'book');

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz'));
