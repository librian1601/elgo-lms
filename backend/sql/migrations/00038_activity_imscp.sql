-- M7-03 Wave 4A: IMS Content Package activity (imscp_packages, imscp_progress).

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database', 'imscp'
        ));

-- One row per activity: the revision of the package that is currently shown.
-- Replacing the package replaces revision_id, storage_prefix and files_json
-- together, so readers see either the old package or the new one.
CREATE TABLE imscp_packages (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    revision_id UUID NOT NULL,
    package_filename TEXT NOT NULL CHECK (char_length(btrim(package_filename)) > 0),
    package_size BIGINT NOT NULL CHECK (package_size > 0),
    file_count INT NOT NULL CHECK (file_count > 0),
    total_extracted_bytes BIGINT NOT NULL CHECK (total_extracted_bytes >= 0),
    manifest_title TEXT NOT NULL DEFAULT '',
    -- Tree of {id, title, href, items}.
    toc_json JSONB NOT NULL CHECK (jsonb_typeof(toc_json) = 'array'),
    default_entry_path TEXT NOT NULL CHECK (default_entry_path <> ''),
    storage_prefix TEXT NOT NULL CHECK (storage_prefix <> ''),
    -- Path inside the package -> {key, size, type}.
    files_json JSONB NOT NULL CHECK (jsonb_typeof(files_json) = 'object'),
    uploaded_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- For the ON DELETE SET NULL of a purged account.
CREATE INDEX idx_imscp_packages_uploaded_by
    ON imscp_packages (uploaded_by);

CREATE TABLE imscp_progress (
    activity_id UUID NOT NULL REFERENCES imscp_packages(activity_id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    last_item_id TEXT,
    visited_item_ids JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(visited_item_ids) = 'array'),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (activity_id, user_id)
);

CREATE INDEX idx_imscp_progress_user
    ON imscp_progress (user_id);

-- +goose Down
DROP TABLE IF EXISTS imscp_progress;
DROP TABLE IF EXISTS imscp_packages;

DELETE FROM activities
WHERE kind = 'imscp';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database'
        ));
