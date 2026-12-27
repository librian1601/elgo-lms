-- M7-01 Wave 2A: Feedback (feedback_settings, feedback_questions,
-- feedback_submissions, feedback_respondents, feedback_answers) and Glossary
-- (glossary_settings, glossary_entries).
--
-- user_id, author_id and approved_by hold iam user ids without a foreign key:
-- both modules resolve people through iam, and users are only soft deleted.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary'));

CREATE TABLE feedback_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    anonymous BOOLEAN NOT NULL DEFAULT TRUE,
    allow_multiple BOOLEAN NOT NULL DEFAULT FALSE,
    show_summary_to_students BOOLEAN NOT NULL DEFAULT FALSE,
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_feedback_settings_window CHECK (close_at IS NULL OR open_at IS NULL OR close_at > open_at)
);

-- options is {"choices": [{"id", "label"}]} for single_choice and multi_choice,
-- {"rating_max": n} for rating, and {} for the other kinds.
CREATE TABLE feedback_questions (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES feedback_settings(activity_id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 0),
    kind TEXT NOT NULL
        CHECK (kind IN ('single_choice', 'multi_choice', 'rating', 'short_text', 'long_text', 'label')),
    prompt TEXT NOT NULL CHECK (char_length(btrim(prompt)) > 0),
    required BOOLEAN NOT NULL DEFAULT FALSE,
    options JSONB NOT NULL DEFAULT '{}',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_feedback_questions_label CHECK (kind <> 'label' OR NOT required)
);

CREATE INDEX idx_feedback_questions_activity_pos
    ON feedback_questions (activity_id, position, id);

-- A submission to an anonymous feedback has no user_id, a random (version 4) id
-- and only the UTC day it was sent, so that nothing in the row leads back to the
-- participant: a UUIDv7 would carry the exact time.
CREATE TABLE feedback_submissions (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES feedback_settings(activity_id) ON DELETE CASCADE,
    user_id UUID,
    submitted_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_feedback_submissions_activity
    ON feedback_submissions (activity_id);

-- Who has responded, apart from what they said. The primary key makes one
-- response per participant hold under concurrent requests. It has no time and no
-- submission id on purpose: either would undo the anonymity above.
CREATE TABLE feedback_respondents (
    activity_id UUID NOT NULL REFERENCES feedback_settings(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    PRIMARY KEY (activity_id, user_id)
);

-- value is {"option_ids": [...]}, {"rating": n} or {"text": "..."}.
CREATE TABLE feedback_answers (
    id UUID PRIMARY KEY,
    submission_id UUID NOT NULL REFERENCES feedback_submissions(id) ON DELETE CASCADE,
    question_id UUID NOT NULL REFERENCES feedback_questions(id) ON DELETE CASCADE,
    value JSONB NOT NULL,
    UNIQUE (submission_id, question_id)
);

CREATE INDEX idx_feedback_answers_question
    ON feedback_answers (question_id, id DESC);

CREATE TABLE glossary_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    require_approval BOOLEAN NOT NULL DEFAULT TRUE,
    allow_student_entries BOOLEAN NOT NULL DEFAULT TRUE,
    allow_duplicate_concepts BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- definition_text is the text of definition_html without markup and entities. It
-- is what the search reads, so that "strong" does not match a <strong> tag.
CREATE TABLE glossary_entries (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES glossary_settings(activity_id) ON DELETE CASCADE,
    author_id UUID NOT NULL,
    concept TEXT NOT NULL CHECK (char_length(btrim(concept)) > 0),
    definition_html TEXT NOT NULL,
    definition_text TEXT NOT NULL,
    aliases TEXT[] NOT NULL DEFAULT '{}',
    status TEXT NOT NULL CHECK (status IN ('approved', 'pending')),
    approved_by UUID,
    approved_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_glossary_entries_approval
        CHECK ((status = 'approved') = (approved_at IS NOT NULL) AND (status = 'approved' OR approved_by IS NULL))
);

-- Serves the alphabetical listing and the check for duplicate concepts.
CREATE INDEX idx_glossary_entries_activity_concept
    ON glossary_entries (activity_id, lower(concept), id);

-- The approval queue is short, and read far more often than it changes.
CREATE INDEX idx_glossary_entries_pending
    ON glossary_entries (activity_id, author_id)
    WHERE status = 'pending';

-- +goose Down
DROP TABLE IF EXISTS glossary_entries;
DROP TABLE IF EXISTS glossary_settings;
DROP TABLE IF EXISTS feedback_answers;
DROP TABLE IF EXISTS feedback_respondents;
DROP TABLE IF EXISTS feedback_submissions;
DROP TABLE IF EXISTS feedback_questions;
DROP TABLE IF EXISTS feedback_settings;

DELETE FROM activities
WHERE kind IN ('feedback', 'glossary');

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book', 'forum', 'choice', 'attendance'));
