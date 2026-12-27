-- M7-02 Wave 3A: Lesson (lesson_settings, lesson_pages, lesson_branches,
-- lesson_attempts, lesson_attempt_steps), and lessons as a source of grades.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson'
        ));

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN ('assignment', 'quiz', 'lesson', 'manual'));

CREATE TABLE lesson_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00 CHECK (max_score > 0),
    -- NULL allows any number of attempts.
    max_attempts INT CHECK (max_attempts IS NULL OR max_attempts > 0),
    allow_review BOOLEAN NOT NULL DEFAULT TRUE,
    grading_method TEXT NOT NULL DEFAULT 'highest'
        CHECK (grading_method IN ('highest', 'latest', 'average')),
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_lesson_settings_window
        CHECK (open_at IS NULL OR close_at IS NULL OR close_at > open_at)
);

CREATE TABLE lesson_pages (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES lesson_settings(activity_id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 0),
    kind TEXT NOT NULL CHECK (kind IN ('content', 'question')),
    question_type TEXT CHECK (question_type IN ('mcq', 'true_false', 'short_text')),
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    body_html TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_lesson_pages_question_type
        CHECK ((kind = 'question') = (question_type IS NOT NULL))
);

CREATE INDEX idx_lesson_pages_activity_pos
    ON lesson_pages (activity_id, position, id);

-- The buttons of a content page and the answers of a question page, with what
-- each of them leads to.
CREATE TABLE lesson_branches (
    id UUID PRIMARY KEY,
    page_id UUID NOT NULL REFERENCES lesson_pages(id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 0),
    label TEXT NOT NULL DEFAULT '',
    -- For short_text questions: the accepted answer, or NULL for any other one.
    answer_text TEXT,
    response_html TEXT,
    is_correct BOOLEAN NOT NULL DEFAULT FALSE,
    score NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (score >= 0),
    jump_type TEXT NOT NULL DEFAULT 'next_page'
        CHECK (jump_type IN ('next_page', 'previous_page', 'this_page', 'end_of_lesson', 'specific_page')),
    -- Of the same lesson, which the module checks. A specific_page jump whose
    -- target is gone leads to the next page.
    jump_target_page_id UUID REFERENCES lesson_pages(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_lesson_branches_target
        CHECK (jump_target_page_id IS NULL OR jump_type = 'specific_page')
);

CREATE INDEX idx_lesson_branches_page_pos
    ON lesson_branches (page_id, position, id);

CREATE INDEX idx_lesson_branches_target
    ON lesson_branches (jump_target_page_id)
    WHERE jump_target_page_id IS NOT NULL;

CREATE TABLE lesson_attempts (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES lesson_settings(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL CHECK (attempt_number >= 1),
    status TEXT NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'completed')),
    -- The page the participant is on; NULL once the attempt is completed.
    current_page_id UUID REFERENCES lesson_pages(id) ON DELETE SET NULL,
    -- The number of its steps, to refuse one sent twice.
    step_count INT NOT NULL DEFAULT 0 CHECK (step_count >= 0),
    earned_points NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (earned_points >= 0),
    max_points NUMERIC(10,2) NOT NULL DEFAULT 0 CHECK (max_points >= 0),
    -- On the scale of lesson_settings.max_score, and rescaled along with it.
    score NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (score >= 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_lesson_attempts_number UNIQUE (activity_id, user_id, attempt_number),
    CONSTRAINT chk_lesson_attempts_completed
        CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);

-- A participant has at most one attempt under way in a lesson.
CREATE UNIQUE INDEX uq_lesson_attempts_open
    ON lesson_attempts (activity_id, user_id)
    WHERE status = 'in_progress';

CREATE INDEX idx_lesson_attempts_activity_started
    ON lesson_attempts (activity_id, started_at DESC, id);

CREATE INDEX idx_lesson_attempts_user
    ON lesson_attempts (user_id);

CREATE INDEX idx_lesson_attempts_current_page
    ON lesson_attempts (current_page_id)
    WHERE current_page_id IS NOT NULL;

-- What a participant did on a page. The answer, whether it was correct and its
-- points are copied from the branch, so that later edits leave them alone.
CREATE TABLE lesson_attempt_steps (
    id UUID PRIMARY KEY,
    attempt_id UUID NOT NULL REFERENCES lesson_attempts(id) ON DELETE CASCADE,
    page_id UUID NOT NULL REFERENCES lesson_pages(id) ON DELETE CASCADE,
    branch_id UUID REFERENCES lesson_branches(id) ON DELETE SET NULL,
    answer_text TEXT,
    -- NULL on content pages.
    is_correct BOOLEAN,
    points_awarded NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (points_awarded >= 0),
    points_possible NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (points_possible >= 0),
    step_order INT NOT NULL CHECK (step_order >= 1),
    metadata JSONB NOT NULL DEFAULT '{}',
    answered_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_lesson_attempt_steps_order UNIQUE (attempt_id, step_order)
);

CREATE INDEX idx_lesson_attempt_steps_page
    ON lesson_attempt_steps (page_id);

CREATE INDEX idx_lesson_attempt_steps_branch
    ON lesson_attempt_steps (branch_id)
    WHERE branch_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS lesson_attempt_steps;
DROP TABLE IF EXISTS lesson_attempts;
DROP TABLE IF EXISTS lesson_branches;
DROP TABLE IF EXISTS lesson_pages;
DROP TABLE IF EXISTS lesson_settings;

DELETE FROM grade_items
WHERE source_type = 'lesson';

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN ('assignment', 'quiz', 'manual'));

DELETE FROM activities
WHERE kind = 'lesson';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki'
        ));
