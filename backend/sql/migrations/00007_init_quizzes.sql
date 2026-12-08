-- +goose Up
-- The detail of an activity of kind 'quiz'.
CREATE TABLE quizzes (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    instructions TEXT NOT NULL DEFAULT '',
    time_limit_seconds INT CHECK (time_limit_seconds IS NULL OR time_limit_seconds > 0),
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    max_attempts INT NOT NULL DEFAULT 1 CHECK (max_attempts > 0),
    shuffle_questions BOOLEAN NOT NULL DEFAULT FALSE,
    shuffle_options BOOLEAN NOT NULL DEFAULT FALSE,
    show_results_mode TEXT NOT NULL DEFAULT 'after_close'
        CHECK (show_results_mode IN ('immediately', 'after_close', 'never')),
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00 CHECK (max_score > 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_quizzes_window CHECK (
        open_at IS NULL OR close_at IS NULL OR close_at >= open_at
    )
);

-- The questions chosen for a quiz, with their order and worth in this quiz.
--
-- question_id here and in quiz_responses is checked at commit. A question in use
-- still cannot be removed, but a course can: its cascades delete the questions
-- before the rows that refer to them, which an immediate check would refuse.
-- A reference to a missing question is likewise reported by COMMIT.
CREATE TABLE quiz_questions (
    id UUID PRIMARY KEY,
    quiz_id UUID NOT NULL REFERENCES quizzes(activity_id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES questions(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    points NUMERIC(6,2) NOT NULL CHECK (points > 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_quiz_questions_quiz_question UNIQUE (quiz_id, question_id)
);

CREATE INDEX idx_quiz_questions_quiz_position
    ON quiz_questions (quiz_id, position);

CREATE INDEX idx_quiz_questions_question
    ON quiz_questions (question_id);

CREATE TABLE quiz_attempts (
    id UUID PRIMARY KEY,
    quiz_id UUID NOT NULL REFERENCES quizzes(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL CHECK (attempt_number > 0),
    status TEXT NOT NULL DEFAULT 'in_progress'
        CHECK (status IN ('in_progress', 'submitted', 'auto_submitted', 'grading', 'graded')),
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- When the server ends the attempt. The client's clock is never trusted.
    deadline_at TIMESTAMPTZ,
    submitted_at TIMESTAMPTZ,
    -- The order of questions and options, frozen at the start so that a shuffled
    -- attempt looks the same after a reload.
    question_order JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(question_order) = 'array'),
    score NUMERIC(6,2) CHECK (score IS NULL OR score >= 0),
    max_score NUMERIC(6,2) NOT NULL CHECK (max_score > 0),
    graded_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_quiz_attempts_user_number UNIQUE (quiz_id, user_id, attempt_number),
    CONSTRAINT chk_quiz_attempts_deadline CHECK (
        deadline_at IS NULL OR deadline_at >= started_at
    )
);

-- One running attempt per student and quiz, also under concurrent starts.
CREATE UNIQUE INDEX uq_quiz_attempts_active_user
    ON quiz_attempts (quiz_id, user_id)
    WHERE status = 'in_progress';

CREATE INDEX idx_quiz_attempts_quiz_status
    ON quiz_attempts (quiz_id, status);

CREATE INDEX idx_quiz_attempts_user_quiz
    ON quiz_attempts (user_id, quiz_id);

-- For the sweeper that submits expired attempts.
CREATE INDEX idx_quiz_attempts_deadline_in_progress
    ON quiz_attempts (deadline_at)
    WHERE status = 'in_progress' AND deadline_at IS NOT NULL;

-- One answer per question of an attempt. Autosave is an upsert that applies only
-- when EXCLUDED.seq > quiz_responses.seq, so a replayed or late request cannot
-- overwrite a newer answer.
CREATE TABLE quiz_responses (
    id UUID PRIMARY KEY,
    attempt_id UUID NOT NULL REFERENCES quiz_attempts(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES questions(id)
        ON DELETE NO ACTION DEFERRABLE INITIALLY DEFERRED,
    seq BIGINT NOT NULL DEFAULT 0 CHECK (seq >= 0),
    answer_payload JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(answer_payload) = 'object'),
    -- NULL until graded.
    is_correct BOOLEAN,
    points_awarded NUMERIC(6,2) CHECK (points_awarded IS NULL OR points_awarded >= 0),
    feedback TEXT NOT NULL DEFAULT '',
    graded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    graded_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    answered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_quiz_responses_attempt_question UNIQUE (attempt_id, question_id)
);

-- Lookups by attempt use uq_quiz_responses_attempt_question.
CREATE INDEX idx_quiz_responses_question
    ON quiz_responses (question_id);

CREATE INDEX idx_quiz_responses_graded_by
    ON quiz_responses (graded_by)
    WHERE graded_by IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS quiz_responses;
DROP TABLE IF EXISTS quiz_attempts;
DROP TABLE IF EXISTS quiz_questions;
DROP TABLE IF EXISTS quizzes;
