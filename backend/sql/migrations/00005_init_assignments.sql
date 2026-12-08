-- +goose Up
CREATE TABLE assignments (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    instructions TEXT NOT NULL DEFAULT '',
    submission_type TEXT NOT NULL DEFAULT 'both' CHECK (submission_type IN ('text', 'file', 'both')),
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00 CHECK (max_score > 0),
    due_at TIMESTAMPTZ,
    allow_late BOOLEAN NOT NULL DEFAULT TRUE,
    late_cutoff_at TIMESTAMPTZ,
    max_file_size_bytes BIGINT NOT NULL DEFAULT 10485760 CHECK (max_file_size_bytes > 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_assignments_cutoff CHECK (
        late_cutoff_at IS NULL OR due_at IS NULL OR late_cutoff_at >= due_at
    )
);

CREATE TABLE assignment_submissions (
    id UUID PRIMARY KEY,
    assignment_id UUID NOT NULL REFERENCES assignments(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'submitted' CHECK (status IN ('submitted', 'graded')),
    text_content TEXT NOT NULL DEFAULT '',
    storage_key TEXT,
    file_name TEXT,
    mime_type TEXT,
    file_size BIGINT CHECK (file_size IS NULL OR file_size >= 0),
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    is_late BOOLEAN NOT NULL DEFAULT FALSE,
    score NUMERIC(6,2) CHECK (score IS NULL OR score >= 0),
    feedback TEXT NOT NULL DEFAULT '',
    graded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    graded_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_assignment_submissions_user UNIQUE (assignment_id, user_id),
    CONSTRAINT chk_assignment_submissions_file CHECK (
        num_nonnulls(storage_key, file_name, mime_type, file_size) IN (0, 4)
    ),
    -- graded_by is left out: removing the grader keeps the grade.
    CONSTRAINT chk_assignment_submissions_grade CHECK (
        (status = 'graded' AND score IS NOT NULL AND graded_at IS NOT NULL)
        OR (status = 'submitted' AND score IS NULL AND graded_at IS NULL)
    )
);

CREATE INDEX idx_assignment_submissions_status
    ON assignment_submissions (assignment_id, status, submitted_at);

CREATE INDEX idx_assignment_submissions_user
    ON assignment_submissions (user_id);

CREATE INDEX idx_assignment_submissions_graded_by
    ON assignment_submissions (graded_by)
    WHERE graded_by IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS assignment_submissions;
DROP TABLE IF EXISTS assignments;
