-- +goose Up
-- Adds per-quiz grading aggregation method for multi-attempt quizzes.
ALTER TABLE quizzes
    ADD COLUMN grading_method TEXT NOT NULL DEFAULT 'highest'
    CHECK (grading_method IN ('highest', 'average', 'first', 'last'));

-- +goose Down
ALTER TABLE quizzes
    DROP COLUMN IF EXISTS grading_method;
