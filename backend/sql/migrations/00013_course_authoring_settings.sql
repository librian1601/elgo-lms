-- M6B-01: course authoring form expansion (identity, visibility, schedule,
-- cover image, 6 collapsible setting groups, and course tags).

-- +goose Up
ALTER TABLE courses
    ADD COLUMN id_number TEXT,
    ADD COLUMN visible BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN start_date TIMESTAMPTZ,
    ADD COLUMN end_date TIMESTAMPTZ,
    ADD COLUMN image_storage_key TEXT,
    ADD COLUMN course_format TEXT NOT NULL DEFAULT 'topics',
    ADD COLUMN hidden_sections TEXT NOT NULL DEFAULT 'collapsed',
    ADD COLUMN course_layout TEXT NOT NULL DEFAULT 'all_sections',
    ADD COLUMN force_language TEXT NOT NULL DEFAULT '',
    ADD COLUMN announcements_count INT NOT NULL DEFAULT 5,
    ADD COLUMN show_grades BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN show_activity_dates BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN max_upload_bytes BIGINT NOT NULL DEFAULT 26214400,
    ADD COLUMN completion_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN show_completion_conditions BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN group_mode TEXT NOT NULL DEFAULT 'none',
    ADD COLUMN force_group_mode BOOLEAN NOT NULL DEFAULT FALSE,
    ADD CONSTRAINT chk_courses_date_range
        CHECK (start_date IS NULL OR end_date IS NULL OR end_date > start_date),
    ADD CONSTRAINT chk_courses_format
        CHECK (course_format IN ('topics', 'weekly', 'single_activity')),
    ADD CONSTRAINT chk_courses_hidden_sections
        CHECK (hidden_sections IN ('collapsed', 'invisible')),
    ADD CONSTRAINT chk_courses_layout
        CHECK (course_layout IN ('all_sections', 'one_section_per_page')),
    ADD CONSTRAINT chk_courses_force_language
        CHECK (force_language IN ('', 'id', 'en')),
    ADD CONSTRAINT chk_courses_announcements_count
        CHECK (announcements_count BETWEEN 0 AND 10),
    ADD CONSTRAINT chk_courses_max_upload_bytes
        CHECK (max_upload_bytes > 0),
    ADD CONSTRAINT chk_courses_group_mode
        CHECK (group_mode IN ('none', 'separate', 'visible'));

-- id_number is optional; when set it is unique among active courses, ignoring case.
CREATE UNIQUE INDEX uq_courses_id_number_active
    ON courses (LOWER(id_number))
    WHERE id_number IS NOT NULL AND id_number <> '' AND deleted_at IS NULL;

-- Each stored cover image belongs to one course; the image route looks it up.
CREATE UNIQUE INDEX uq_courses_image_storage_key
    ON courses (image_storage_key)
    WHERE image_storage_key IS NOT NULL;

-- Course tags are shared across courses for autocomplete. name preserves the
-- first spelling entered; name_key enforces case-insensitive uniqueness.
CREATE TABLE course_tags (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL GENERATED ALWAYS AS (lower(name)) STORED,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- text_pattern_ops serves prefix LIKE autocomplete queries.
CREATE UNIQUE INDEX uq_course_tags_name_key
    ON course_tags (name_key text_pattern_ops);

CREATE TABLE course_tag_assignments (
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    tag_id UUID NOT NULL REFERENCES course_tags(id) ON DELETE CASCADE,
    position SMALLINT NOT NULL CHECK (position >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (course_id, tag_id)
);

-- Index FK tag_id for fast tag deletes and EXISTS autocomplete lookups.
CREATE INDEX idx_course_tag_assignments_tag_id
    ON course_tag_assignments (tag_id);

-- +goose Down
DROP TABLE IF EXISTS course_tag_assignments;
DROP TABLE IF EXISTS course_tags;

DROP INDEX IF EXISTS uq_courses_image_storage_key;
DROP INDEX IF EXISTS uq_courses_id_number_active;

ALTER TABLE courses
    DROP CONSTRAINT IF EXISTS chk_courses_group_mode,
    DROP CONSTRAINT IF EXISTS chk_courses_max_upload_bytes,
    DROP CONSTRAINT IF EXISTS chk_courses_announcements_count,
    DROP CONSTRAINT IF EXISTS chk_courses_force_language,
    DROP CONSTRAINT IF EXISTS chk_courses_layout,
    DROP CONSTRAINT IF EXISTS chk_courses_hidden_sections,
    DROP CONSTRAINT IF EXISTS chk_courses_format,
    DROP CONSTRAINT IF EXISTS chk_courses_date_range,
    DROP COLUMN IF EXISTS force_group_mode,
    DROP COLUMN IF EXISTS group_mode,
    DROP COLUMN IF EXISTS show_completion_conditions,
    DROP COLUMN IF EXISTS completion_enabled,
    DROP COLUMN IF EXISTS max_upload_bytes,
    DROP COLUMN IF EXISTS show_activity_dates,
    DROP COLUMN IF EXISTS show_grades,
    DROP COLUMN IF EXISTS announcements_count,
    DROP COLUMN IF EXISTS force_language,
    DROP COLUMN IF EXISTS course_layout,
    DROP COLUMN IF EXISTS hidden_sections,
    DROP COLUMN IF EXISTS course_format,
    DROP COLUMN IF EXISTS image_storage_key,
    DROP COLUMN IF EXISTS end_date,
    DROP COLUMN IF EXISTS start_date,
    DROP COLUMN IF EXISTS visible,
    DROP COLUMN IF EXISTS id_number;
