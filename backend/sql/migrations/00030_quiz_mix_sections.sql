-- One list for a quiz with sub-tests: during the exam the questions and their
-- numbers are shown without the sub-tests, and are shuffled across them when
-- the quiz shuffles its questions. Scoring stays per sub-test.

-- +goose Up
ALTER TABLE quizzes
    ADD COLUMN mix_sections BOOLEAN NOT NULL DEFAULT FALSE;

-- The choice as it was when the attempt started, like section_snapshot, so that
-- later edits of the quiz do not change how an attempt is shown.
ALTER TABLE quiz_attempts
    ADD COLUMN mix_sections BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE quiz_attempts
    DROP COLUMN IF EXISTS mix_sections;

ALTER TABLE quizzes
    DROP COLUMN IF EXISTS mix_sections;
