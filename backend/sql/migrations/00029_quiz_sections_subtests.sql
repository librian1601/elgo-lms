-- Sub-tests of a quiz (SKD CPNS / CAT BKN style): named groups of its slots,
-- each with its own maximum score and passing score, under one common timer.

-- +goose Up

-- A sub-test. max_score NULL means the sum of the points of its slots; a value
-- rescales the points earned to it. passing_score NULL means no threshold. A
-- quiz without rows here is scored on quizzes.max_score, as before.
CREATE TABLE quiz_sections (
    id UUID PRIMARY KEY,
    quiz_id UUID NOT NULL REFERENCES quizzes(activity_id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    max_score NUMERIC(8,2) CHECK (max_score IS NULL OR max_score > 0),
    passing_score NUMERIC(8,2) CHECK (passing_score IS NULL OR passing_score >= 0),
    shuffle_questions BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_quiz_sections_quiz_position
    ON quiz_sections (quiz_id, position);

-- NULL for a slot outside every sub-test. The service checks that the sub-test
-- belongs to the quiz of the slot, holding the lock on the quiz.
ALTER TABLE quiz_questions
    ADD COLUMN section_id UUID REFERENCES quiz_sections(id) ON DELETE SET NULL;

CREATE INDEX idx_quiz_questions_quiz_section_position
    ON quiz_questions (quiz_id, section_id, position);

-- Deleting a sub-test looks its slots up by section_id alone, which the index
-- above, led by quiz_id, cannot serve.
CREATE INDEX idx_quiz_questions_section
    ON quiz_questions (section_id)
    WHERE section_id IS NOT NULL;

-- section_snapshot freezes the sub-tests when an attempt starts, and
-- section_scores keeps what each one earned once the attempt is graded, so that
-- later edits of the quiz change neither. Both stay '[]' without sub-tests.
ALTER TABLE quiz_attempts
    ADD COLUMN section_snapshot JSONB NOT NULL DEFAULT '[]'
        CHECK (jsonb_typeof(section_snapshot) = 'array'),
    ADD COLUMN section_scores JSONB NOT NULL DEFAULT '[]'
        CHECK (jsonb_typeof(section_scores) = 'array');

-- +goose Down
ALTER TABLE quiz_attempts
    DROP COLUMN IF EXISTS section_scores,
    DROP COLUMN IF EXISTS section_snapshot;

DROP INDEX IF EXISTS idx_quiz_questions_section;
DROP INDEX IF EXISTS idx_quiz_questions_quiz_section_position;
ALTER TABLE quiz_questions
    DROP COLUMN IF EXISTS section_id;

DROP TABLE IF EXISTS quiz_sections;
