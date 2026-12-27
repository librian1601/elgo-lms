-- M7-03 Wave 4B: SCORM package activity (scorm_packages, scorm_attempts,
-- scorm_cmi_entries), and SCORM packages as a source of grades.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'imscp',
            'scorm'
        ));

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN (
            'assignment', 'quiz', 'lesson',
            'workshop_submission', 'workshop_assessment',
            'scorm', 'manual'
        ));

-- One row per activity: its settings, and the revision of the package that is
-- currently played. Replacing the package replaces the columns up to files_json
-- together, so players see either the old package or the new one.
CREATE TABLE scorm_packages (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    revision_id UUID NOT NULL,
    scorm_version TEXT NOT NULL CHECK (scorm_version IN ('1.2', '2004')),
    package_filename TEXT NOT NULL CHECK (char_length(btrim(package_filename)) > 0),
    package_size BIGINT NOT NULL CHECK (package_size > 0),
    file_count INT NOT NULL CHECK (file_count > 0),
    total_extracted_bytes BIGINT NOT NULL CHECK (total_extracted_bytes >= 0),
    manifest_title TEXT NOT NULL DEFAULT '',
    -- Tree of {id, title, href, sco, items}.
    scos_json JSONB NOT NULL CHECK (jsonb_typeof(scos_json) = 'array'),
    default_sco_id TEXT NOT NULL CHECK (default_sco_id <> ''),
    storage_prefix TEXT NOT NULL CHECK (storage_prefix <> ''),
    -- Path inside the package -> {key, size, type}.
    files_json JSONB NOT NULL CHECK (jsonb_typeof(files_json) = 'object'),
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00 CHECK (max_score > 0),
    -- NULL allows any number of attempts.
    max_attempts INT CHECK (max_attempts IS NULL OR max_attempts > 0),
    grading_method TEXT NOT NULL DEFAULT 'highest'
        CHECK (grading_method IN ('highest', 'latest', 'average')),
    -- On the scale of max_score; NULL leaves passing to the content.
    passing_score NUMERIC(6,2),
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    uploaded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_scorm_packages_passing_score
        CHECK (passing_score IS NULL OR (passing_score >= 0 AND passing_score <= max_score)),
    CONSTRAINT chk_scorm_packages_window
        CHECK (open_at IS NULL OR close_at IS NULL OR close_at > open_at)
);

-- For the ON DELETE SET NULL of a purged account.
CREATE INDEX idx_scorm_packages_uploaded_by
    ON scorm_packages (uploaded_by);

-- The statuses and scores sum up what the SCOs of the package reported.
CREATE TABLE scorm_attempts (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES scorm_packages(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    attempt_number INT NOT NULL CHECK (attempt_number >= 1),
    status TEXT NOT NULL DEFAULT 'in_progress' CHECK (status IN ('in_progress', 'completed')),
    completion_status TEXT NOT NULL DEFAULT 'not attempted'
        CHECK (completion_status IN ('completed', 'incomplete', 'not attempted', 'unknown')),
    success_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (success_status IN ('passed', 'failed', 'unknown')),
    -- As reported; NULL if several SCOs reported a score.
    score_raw NUMERIC,
    score_min NUMERIC,
    score_max NUMERIC,
    score_scaled NUMERIC,
    -- On the scale of scorm_packages.max_score, and rescaled along with it.
    normalized_score NUMERIC(10,4) CHECK (normalized_score IS NULL OR normalized_score >= 0),
    total_time_seconds INT NOT NULL DEFAULT 0 CHECK (total_time_seconds >= 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_accessed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_scorm_attempts_number UNIQUE (activity_id, user_id, attempt_number),
    CONSTRAINT chk_scorm_attempts_completed
        CHECK ((status = 'completed') = (completed_at IS NOT NULL))
);

-- A participant has at most one attempt under way in a package.
CREATE UNIQUE INDEX uq_scorm_attempts_open
    ON scorm_attempts (activity_id, user_id)
    WHERE status = 'in_progress';

CREATE INDEX idx_scorm_attempts_activity_accessed
    ON scorm_attempts (activity_id, last_accessed_at DESC, id DESC);

CREATE INDEX idx_scorm_attempts_user
    ON scorm_attempts (user_id);

-- The data model of each SCO in an attempt, one element per row.
CREATE TABLE scorm_cmi_entries (
    attempt_id UUID NOT NULL REFERENCES scorm_attempts(id) ON DELETE CASCADE,
    sco_id TEXT NOT NULL,
    cmi_key TEXT NOT NULL,
    cmi_value TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (attempt_id, sco_id, cmi_key)
);

-- +goose Down
DROP TABLE IF EXISTS scorm_cmi_entries;
DROP TABLE IF EXISTS scorm_attempts;
DROP TABLE IF EXISTS scorm_packages;

DELETE FROM grade_items
WHERE source_type = 'scorm';

ALTER TABLE grade_items
    DROP CONSTRAINT IF EXISTS grade_items_source_type_check,
    ADD CONSTRAINT grade_items_source_type_check
        CHECK (source_type IN (
            'assignment', 'quiz', 'lesson',
            'workshop_submission', 'workshop_assessment',
            'manual'
        ));

DELETE FROM activities
WHERE kind = 'scorm';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'imscp'
        ));
