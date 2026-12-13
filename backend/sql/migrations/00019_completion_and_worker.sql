-- +goose Up
-- Background worker job ledger (paired with Redis Streams for durable status,
-- retries, and multi-pod observability) plus Activity Completion & Prerequisites.

CREATE TABLE background_jobs (
    id            UUID        PRIMARY KEY,
    job_type      TEXT        NOT NULL,
    status        TEXT        NOT NULL DEFAULT 'queued',
    payload       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    result        JSONB,
    error_message TEXT,
    attempts      INT         NOT NULL DEFAULT 0,
    max_attempts  INT         NOT NULL DEFAULT 3,
    created_by    UUID,
    started_at    TIMESTAMPTZ,
    finished_at   TIMESTAMPTZ,
    metadata      JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT background_jobs_type_nonempty CHECK (btrim(job_type) <> ''),
    CONSTRAINT background_jobs_status_check CHECK (status IN ('queued', 'running', 'completed', 'failed')),
    CONSTRAINT background_jobs_attempts_nonneg CHECK (attempts >= 0),
    CONSTRAINT background_jobs_max_attempts_pos CHECK (max_attempts >= 1)
);

CREATE INDEX background_jobs_status_created_idx
    ON background_jobs (status, created_at DESC, id DESC);

CREATE INDEX background_jobs_created_by_idx
    ON background_jobs (created_by, created_at DESC, id DESC)
    WHERE created_by IS NOT NULL;

CREATE INDEX background_jobs_type_created_idx
    ON background_jobs (job_type, created_at DESC, id DESC);

-- Activity completion rules (1-to-1 optional row per activity).
CREATE TABLE activity_completion_rules (
    activity_id       UUID          PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    mode              TEXT          NOT NULL DEFAULT 'none',
    require_view      BOOLEAN       NOT NULL DEFAULT FALSE,
    require_submit    BOOLEAN       NOT NULL DEFAULT FALSE,
    require_grade     BOOLEAN       NOT NULL DEFAULT FALSE,
    min_grade_percent NUMERIC(5,2),
    metadata          JSONB         NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ   NOT NULL DEFAULT NOW(),
    CONSTRAINT activity_completion_rules_mode_check CHECK (mode IN ('none', 'manual', 'auto')),
    CONSTRAINT activity_completion_rules_min_grade_check CHECK (
        min_grade_percent IS NULL OR (min_grade_percent >= 0 AND min_grade_percent <= 100)
    )
);

-- Directed prerequisite edges between activities in the same course.
CREATE TABLE activity_prerequisites (
    activity_id              UUID        NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    prerequisite_activity_id UUID        NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (activity_id, prerequisite_activity_id),
    CONSTRAINT activity_prerequisites_not_self CHECK (activity_id <> prerequisite_activity_id)
);

CREATE INDEX activity_prerequisites_prereq_idx
    ON activity_prerequisites (prerequisite_activity_id);

-- Per-user completion state and observed auto-completion signals in metadata.
CREATE TABLE activity_completions (
    activity_id  UUID        NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL,
    status       TEXT        NOT NULL DEFAULT 'incomplete',
    source       TEXT        NOT NULL DEFAULT 'manual',
    completed_at TIMESTAMPTZ,
    metadata     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (activity_id, user_id),
    CONSTRAINT activity_completions_status_check CHECK (status IN ('incomplete', 'completed')),
    CONSTRAINT activity_completions_source_check CHECK (source IN ('manual', 'auto'))
);

CREATE INDEX activity_completions_user_status_idx
    ON activity_completions (user_id, status);

-- +goose Down
DROP TABLE IF EXISTS activity_completions;
DROP TABLE IF EXISTS activity_prerequisites;
DROP TABLE IF EXISTS activity_completion_rules;
DROP TABLE IF EXISTS background_jobs;
