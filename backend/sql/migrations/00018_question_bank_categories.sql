-- +goose Up
-- Question bank categories: per-course hierarchical categories for organizing
-- bank questions without ever cascade-deleting questions when a category is
-- removed. Every course with existing questions receives a deterministic
-- Default root category and all existing questions are assigned to it.

CREATE TABLE question_categories (
    id          UUID        PRIMARY KEY,
    course_id   UUID        NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    parent_id   UUID        REFERENCES question_categories(id),
    name        TEXT        NOT NULL,
    description TEXT        NOT NULL DEFAULT '',
    position    INT         NOT NULL DEFAULT 0,
    is_default  BOOLEAN     NOT NULL DEFAULT FALSE,
    metadata    JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_by  UUID,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at  TIMESTAMPTZ,
    CONSTRAINT question_categories_name_nonempty CHECK (btrim(name) <> ''),
    CONSTRAINT question_categories_position_nonneg CHECK (position >= 0),
    CONSTRAINT question_categories_not_self_parent CHECK (parent_id IS NULL OR parent_id <> id),
    CONSTRAINT question_categories_default_at_root CHECK (NOT is_default OR parent_id IS NULL)
);

-- Case-insensitive unique name among live sibling categories in the same course.
CREATE UNIQUE INDEX question_categories_sibling_name_unique
    ON question_categories (
        course_id,
        COALESCE(parent_id, '00000000-0000-0000-0000-000000000000'::uuid),
        LOWER(BTRIM(name))
    )
    WHERE deleted_at IS NULL;

-- At most one active default category per course.
CREATE UNIQUE INDEX question_categories_one_default_per_course
    ON question_categories (course_id)
    WHERE is_default = TRUE AND deleted_at IS NULL;

CREATE INDEX question_categories_course_idx
    ON question_categories (course_id, position, id)
    WHERE deleted_at IS NULL;

CREATE INDEX question_categories_parent_idx
    ON question_categories (parent_id)
    WHERE parent_id IS NOT NULL AND deleted_at IS NULL;

-- Attach questions to a category; ON DELETE RESTRICT ensures questions are
-- never cascade-deleted if a category row were ever removed directly.
ALTER TABLE questions
    ADD COLUMN category_id UUID REFERENCES question_categories(id) ON DELETE RESTRICT;

CREATE INDEX questions_course_category_idx
    ON questions (course_id, category_id, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;

-- Backfill a Default root category for any course that already holds questions,
-- and assign every existing question to its course's Default category.
INSERT INTO question_categories (id, course_id, parent_id, name, description, position, is_default, metadata)
SELECT gen_random_uuid(), c.course_id, NULL, 'Default', '', 0, TRUE, '{}'::jsonb
FROM (SELECT DISTINCT course_id FROM questions) AS c
ON CONFLICT DO NOTHING;

UPDATE questions AS q
SET category_id = qc.id
FROM question_categories AS qc
WHERE qc.course_id = q.course_id
  AND qc.is_default = TRUE
  AND qc.deleted_at IS NULL
  AND q.category_id IS NULL;

-- +goose Down
DROP INDEX IF EXISTS questions_course_category_idx;
ALTER TABLE questions DROP COLUMN IF EXISTS category_id;
DROP TABLE IF EXISTS question_categories;
