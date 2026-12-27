-- M7-02 Wave 3B: Workshop (workshop_settings, workshop_criteria,
-- workshop_submissions, workshop_assessments, workshop_assessment_scores) and
-- dual gradebook item source types (workshop_submission & workshop_assessment).

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop'
        ));

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN (
            'assignment', 'quiz', 'lesson',
            'workshop_submission', 'workshop_assessment',
            'manual'
        ));

CREATE TABLE workshop_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    phase TEXT NOT NULL DEFAULT 'setup'
        CHECK (phase IN ('setup', 'submission', 'assessment', 'grading', 'closed')),
    submission_max_score NUMERIC(6,2) NOT NULL DEFAULT 80.00
        CHECK (submission_max_score > 0),
    assessment_max_score NUMERIC(6,2) NOT NULL DEFAULT 20.00
        CHECK (assessment_max_score > 0),
    peers_per_submission INT NOT NULL DEFAULT 2
        CHECK (peers_per_submission >= 1 AND peers_per_submission <= 20),
    allow_late_submissions BOOLEAN NOT NULL DEFAULT FALSE,
    anonymous_peer_review BOOLEAN NOT NULL DEFAULT TRUE,
    submission_start_at TIMESTAMPTZ,
    submission_end_at TIMESTAMPTZ,
    assessment_start_at TIMESTAMPTZ,
    assessment_end_at TIMESTAMPTZ,
    instructions_html TEXT NOT NULL DEFAULT '',
    assessment_instructions_html TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_workshop_submission_window
        CHECK (submission_start_at IS NULL OR submission_end_at IS NULL OR submission_end_at > submission_start_at),
    CONSTRAINT chk_workshop_assessment_window
        CHECK (assessment_start_at IS NULL OR assessment_end_at IS NULL OR assessment_end_at > assessment_start_at)
);

CREATE TABLE workshop_criteria (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES workshop_settings(activity_id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 0),
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    max_points NUMERIC(6,2) NOT NULL CHECK (max_points > 0),
    weight NUMERIC(5,2) NOT NULL DEFAULT 1.00 CHECK (weight > 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_workshop_criteria_activity_pos
    ON workshop_criteria (activity_id, position, id);

CREATE TABLE workshop_submissions (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES workshop_settings(activity_id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    content_html TEXT NOT NULL DEFAULT '',
    attachment_key TEXT,
    attachment_name TEXT,
    attachment_size BIGINT CHECK (attachment_size IS NULL OR attachment_size >= 0),
    attachment_mime TEXT,
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    override_grade NUMERIC(6,2) CHECK (override_grade IS NULL OR override_grade >= 0),
    teacher_feedback TEXT,
    computed_grade NUMERIC(6,2) CHECK (computed_grade IS NULL OR computed_grade >= 0),
    graded_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    CONSTRAINT uq_workshop_submissions_activity_author UNIQUE (activity_id, author_id),
    CONSTRAINT chk_workshop_submissions_attachment
        CHECK ((attachment_key IS NULL) = (attachment_name IS NULL))
);

CREATE INDEX idx_workshop_submissions_activity_submitted
    ON workshop_submissions (activity_id, submitted_at ASC, id ASC);

CREATE INDEX idx_workshop_submissions_author
    ON workshop_submissions (author_id);

CREATE TABLE workshop_assessments (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES workshop_settings(activity_id) ON DELETE CASCADE,
    submission_id UUID NOT NULL REFERENCES workshop_submissions(id) ON DELETE CASCADE,
    reviewer_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'submitted')),
    overall_feedback TEXT NOT NULL DEFAULT '',
    total_score NUMERIC(6,2) CHECK (total_score IS NULL OR total_score >= 0),
    grading_grade NUMERIC(6,2) CHECK (grading_grade IS NULL OR grading_grade >= 0),
    override_grading_grade NUMERIC(6,2) CHECK (override_grading_grade IS NULL OR override_grading_grade >= 0),
    submitted_at TIMESTAMPTZ,
    graded_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_workshop_assessments_submission_reviewer UNIQUE (submission_id, reviewer_id),
    CONSTRAINT chk_workshop_assessments_submitted
        CHECK ((status = 'submitted') = (submitted_at IS NOT NULL))
);

CREATE INDEX idx_workshop_assessments_activity_reviewer
    ON workshop_assessments (activity_id, reviewer_id, status);

CREATE INDEX idx_workshop_assessments_submission
    ON workshop_assessments (submission_id);

CREATE INDEX idx_workshop_assessments_reviewer
    ON workshop_assessments (reviewer_id);

CREATE TABLE workshop_assessment_scores (
    id UUID PRIMARY KEY,
    assessment_id UUID NOT NULL REFERENCES workshop_assessments(id) ON DELETE CASCADE,
    criterion_id UUID NOT NULL REFERENCES workshop_criteria(id) ON DELETE CASCADE,
    points NUMERIC(6,2) NOT NULL CHECK (points >= 0),
    comment TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_workshop_assessment_scores_pair UNIQUE (assessment_id, criterion_id)
);

CREATE INDEX idx_workshop_assessment_scores_criterion
    ON workshop_assessment_scores (criterion_id);

-- +goose Down
DROP TABLE IF EXISTS workshop_assessment_scores;
DROP TABLE IF EXISTS workshop_assessments;
DROP TABLE IF EXISTS workshop_submissions;
DROP TABLE IF EXISTS workshop_criteria;
DROP TABLE IF EXISTS workshop_settings;

DELETE FROM grade_items
WHERE source_type IN ('workshop_submission', 'workshop_assessment');

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN ('assignment', 'quiz', 'lesson', 'manual'));

DELETE FROM activities
WHERE kind = 'workshop';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson'
        ));
