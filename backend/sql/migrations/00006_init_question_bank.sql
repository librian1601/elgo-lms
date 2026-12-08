-- +goose Up
-- The question bank of a course.
CREATE TABLE questions (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('mcq', 'multi_select', 'true_false', 'short_answer', 'essay')),
    -- Markdown exactly as written; clients sanitize it before rendering.
    prompt TEXT NOT NULL,
    -- Options, answer key, short answer tolerance or essay rubric, by kind. It
    -- holds the answers, so it must never be returned whole to a quiz taker.
    payload JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(payload) = 'object'),
    default_points NUMERIC(6,2) NOT NULL DEFAULT 1.00 CHECK (default_points > 0),
    tags TEXT[] NOT NULL DEFAULT '{}',
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_questions_course_kind_active
    ON questions (course_id, kind)
    WHERE deleted_at IS NULL;

-- Serves the array operators (@>, &&), not "= ANY(tags)".
CREATE INDEX idx_questions_tags_active
    ON questions USING GIN (tags)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_questions_created_by
    ON questions (created_by);

-- +goose Down
DROP TABLE IF EXISTS questions;
