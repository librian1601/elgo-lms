-- Quiz authoring: pages and random question slots in quiz_questions, teacher
-- preview attempts in quiz_attempts, and unlimited attempts (max_attempts = 0).

-- +goose Up

-- Pages and random slots. A fixed slot names one bank question; a random slot
-- names a category instead, and each attempt draws one live question from it
-- (and from its subcategories when random_include_subcategories) when it starts.
--
-- random_category_id is checked at commit, like question_id: categories are
-- only ever soft-deleted, and the service refuses to delete one that a live
-- quiz draws from, so the reference only meets a hard delete when a whole course
-- goes. Its cascades remove the categories and the slots in one transaction, in
-- an order an immediate (RESTRICT) check would refuse. A delete of a category
-- that slots still name fails at COMMIT, as RESTRICT would fail it at once.
ALTER TABLE quiz_questions
    ADD COLUMN page_number INT NOT NULL DEFAULT 1 CHECK (page_number >= 1),
    ADD COLUMN slot_type TEXT NOT NULL DEFAULT 'fixed' CHECK (slot_type IN ('fixed', 'random')),
    ADD COLUMN random_category_id UUID REFERENCES question_categories(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    ADD COLUMN random_include_subcategories BOOLEAN NOT NULL DEFAULT FALSE;

ALTER TABLE quiz_questions ALTER COLUMN question_id DROP NOT NULL;

ALTER TABLE quiz_questions
    ADD CONSTRAINT chk_quiz_questions_slot CHECK (
        (slot_type = 'fixed' AND question_id IS NOT NULL AND random_category_id IS NULL)
        OR (slot_type = 'random' AND question_id IS NULL AND random_category_id IS NOT NULL)
    );

-- A question at most once per quiz; random slots may repeat a category.
ALTER TABLE quiz_questions DROP CONSTRAINT uq_quiz_questions_quiz_question;
CREATE UNIQUE INDEX uq_quiz_questions_quiz_question
    ON quiz_questions (quiz_id, question_id)
    WHERE question_id IS NOT NULL;

-- For "which quizzes draw from this category", asked before a category is deleted.
CREATE INDEX idx_quiz_questions_random_category
    ON quiz_questions (random_category_id)
    WHERE random_category_id IS NOT NULL;

-- Preview attempts of teachers. They never reach the gradebook, activity
-- completion, the attempt list or live proctoring. uq_quiz_attempts_active_user
-- still allows one running attempt per user and quiz, preview or not, and
-- uq_quiz_attempts_user_number numbers both kinds in one sequence.
ALTER TABLE quiz_attempts
    ADD COLUMN is_preview BOOLEAN NOT NULL DEFAULT FALSE;

-- 0 means unlimited attempts.
ALTER TABLE quizzes DROP CONSTRAINT quizzes_max_attempts_check;
ALTER TABLE quizzes
    ADD CONSTRAINT quizzes_max_attempts_check CHECK (max_attempts >= 0);

-- +goose Down

-- Unlimited becomes the largest limit the service accepts.
UPDATE quizzes SET max_attempts = 100 WHERE max_attempts = 0;
ALTER TABLE quizzes DROP CONSTRAINT quizzes_max_attempts_check;
ALTER TABLE quizzes
    ADD CONSTRAINT quizzes_max_attempts_check CHECK (max_attempts > 0);

-- Previews would otherwise pass for real attempts.
DELETE FROM quiz_attempts WHERE is_preview;
ALTER TABLE quiz_attempts DROP COLUMN is_preview;

-- Random slots have no question to keep.
DELETE FROM quiz_questions WHERE slot_type = 'random';
DROP INDEX IF EXISTS idx_quiz_questions_random_category;
DROP INDEX IF EXISTS uq_quiz_questions_quiz_question;
ALTER TABLE quiz_questions
    ADD CONSTRAINT uq_quiz_questions_quiz_question UNIQUE (quiz_id, question_id);
ALTER TABLE quiz_questions DROP CONSTRAINT chk_quiz_questions_slot;
ALTER TABLE quiz_questions ALTER COLUMN question_id SET NOT NULL;
ALTER TABLE quiz_questions
    DROP COLUMN random_include_subcategories,
    DROP COLUMN random_category_id,
    DROP COLUMN slot_type,
    DROP COLUMN page_number;
