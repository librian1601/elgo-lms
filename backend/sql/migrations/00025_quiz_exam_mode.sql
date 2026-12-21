-- +goose Up
-- Adds the exam page type of a quiz: 'standard' keeps the usual exit
-- navigation, 'strict' hides it and asks the browser to stay in fullscreen
-- while an attempt runs. Existing quizzes stay 'standard'.
ALTER TABLE quizzes
    ADD COLUMN exam_mode TEXT NOT NULL DEFAULT 'standard'
    CHECK (exam_mode IN ('standard', 'strict'));

-- +goose Down
ALTER TABLE quizzes
    DROP COLUMN IF EXISTS exam_mode;
