-- M7-03 Wave 4C: H5P activity (h5p_packages, h5p_results).

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'imscp',
            'scorm', 'h5p'
        ));

-- One row per activity: its opening times, and the revision of the package that
-- is currently played. Replacing the package replaces the columns up to
-- files_json together, so players see either the old package or the new one.
CREATE TABLE h5p_packages (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    revision_id UUID NOT NULL,
    package_filename TEXT NOT NULL CHECK (char_length(btrim(package_filename)) > 0),
    package_size BIGINT NOT NULL CHECK (package_size > 0),
    file_count INT NOT NULL CHECK (file_count > 0),
    total_extracted_bytes BIGINT NOT NULL CHECK (total_extracted_bytes >= 0),
    h5p_title TEXT NOT NULL CHECK (h5p_title <> ''),
    main_library TEXT NOT NULL CHECK (main_library <> ''),
    main_library_version TEXT NOT NULL CHECK (main_library_version <> ''),
    -- The libraries to load, each after those it depends on:
    -- [{machine_name, major, minor, patch, folder, css, js}].
    libraries_json JSONB NOT NULL CHECK (jsonb_typeof(libraries_json) = 'array'),
    -- h5p.json as it was uploaded: title, language, authors, licence.
    h5p_meta_json JSONB NOT NULL CHECK (jsonb_typeof(h5p_meta_json) = 'object'),
    storage_prefix TEXT NOT NULL CHECK (storage_prefix <> ''),
    -- Path inside the package -> {key, size, type}.
    files_json JSONB NOT NULL CHECK (jsonb_typeof(files_json) = 'object'),
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    uploaded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_h5p_packages_window
        CHECK (open_at IS NULL OR close_at IS NULL OR close_at > open_at)
);

-- For the ON DELETE SET NULL of a purged account.
CREATE INDEX idx_h5p_packages_uploaded_by
    ON h5p_packages (uploaded_by);

-- What a participant has achieved in the content so far, over every session.
-- A result outlives a replacement of the package.
CREATE TABLE h5p_results (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES h5p_packages(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'in_progress'
        CHECK (status IN ('in_progress', 'completed', 'passed', 'failed')),
    completed BOOLEAN NOT NULL DEFAULT FALSE,
    -- NULL until the content says whether the participant passed.
    success BOOLEAN,
    -- The best score, as the content reported it.
    score_raw NUMERIC,
    score_min NUMERIC,
    score_max NUMERIC,
    score_scaled NUMERIC CHECK (score_scaled IS NULL OR score_scaled BETWEEN -1 AND 1),
    duration_seconds INT NOT NULL DEFAULT 0 CHECK (duration_seconds >= 0),
    statement_count INT NOT NULL DEFAULT 0 CHECK (statement_count >= 0),
    last_verb TEXT,
    -- The latest sessions, [{id, sequence, seconds}]: tells statements that are
    -- sent again from new ones.
    sessions_json JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(sessions_json) = 'array'),
    metadata JSONB NOT NULL DEFAULT '{}',
    first_interacted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_h5p_results_participant UNIQUE (activity_id, user_id),
    CONSTRAINT chk_h5p_results_completed
        CHECK (completed = (completed_at IS NOT NULL))
);

CREATE INDEX idx_h5p_results_activity_updated
    ON h5p_results (activity_id, updated_at DESC, id DESC);

CREATE INDEX idx_h5p_results_user
    ON h5p_results (user_id);

-- +goose Down
DROP TABLE IF EXISTS h5p_results;
DROP TABLE IF EXISTS h5p_packages;

DELETE FROM activities
WHERE kind = 'h5p';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'imscp',
            'scorm'
        ));
