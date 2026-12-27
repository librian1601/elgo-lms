-- M7-02 Wave 3C: Database activity (database_settings, database_fields,
-- database_entries, database_entry_values).

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop', 'database'
        ));

CREATE TABLE database_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    require_approval BOOLEAN NOT NULL DEFAULT FALSE,
    allow_student_entries BOOLEAN NOT NULL DEFAULT TRUE,
    max_entries_per_user INT CHECK (max_entries_per_user IS NULL OR max_entries_per_user >= 1),
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_database_window
        CHECK (open_at IS NULL OR close_at IS NULL OR close_at > open_at)
);

CREATE TABLE database_fields (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES database_settings(activity_id) ON DELETE CASCADE,
    position INT NOT NULL CHECK (position >= 0),
    name TEXT NOT NULL CHECK (char_length(btrim(name)) > 0),
    field_type TEXT NOT NULL CHECK (field_type IN (
        'text', 'textarea', 'number', 'date', 'url',
        'select', 'multiselect', 'checkbox', 'file', 'image'
    )),
    description TEXT NOT NULL DEFAULT '',
    required BOOLEAN NOT NULL DEFAULT FALSE,
    show_in_list BOOLEAN NOT NULL DEFAULT TRUE,
    options JSONB NOT NULL DEFAULT '[]',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX uq_database_fields_activity_name_lower
    ON database_fields (activity_id, LOWER(btrim(name)));

CREATE INDEX idx_database_fields_activity_pos
    ON database_fields (activity_id, position, id);

CREATE TABLE database_entries (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES database_settings(activity_id) ON DELETE CASCADE,
    author_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status TEXT NOT NULL DEFAULT 'approved' CHECK (status IN ('approved', 'pending')),
    approved_by UUID REFERENCES users(id) ON DELETE SET NULL,
    approved_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_database_entries_activity_status_created
    ON database_entries (activity_id, status, created_at DESC, id DESC);

CREATE INDEX idx_database_entries_activity_author
    ON database_entries (activity_id, author_id);

CREATE INDEX idx_database_entries_author
    ON database_entries (author_id);

CREATE TABLE database_entry_values (
    id UUID PRIMARY KEY,
    entry_id UUID NOT NULL REFERENCES database_entries(id) ON DELETE CASCADE,
    field_id UUID NOT NULL REFERENCES database_fields(id) ON DELETE CASCADE,
    value_text TEXT,
    value_number NUMERIC(18,4),
    value_bool BOOLEAN,
    value_date DATE,
    value_json JSONB,
    file_key TEXT,
    file_name TEXT,
    file_size BIGINT CHECK (file_size IS NULL OR file_size >= 0),
    file_mime TEXT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_database_entry_values_entry_field UNIQUE (entry_id, field_id),
    CONSTRAINT chk_database_entry_values_file CHECK ((file_key IS NULL) = (file_name IS NULL))
);

CREATE INDEX idx_database_entry_values_field
    ON database_entry_values (field_id);

CREATE INDEX idx_database_entry_values_entry
    ON database_entry_values (entry_id);

-- +goose Down
DROP TABLE IF EXISTS database_entry_values;
DROP TABLE IF EXISTS database_entries;
DROP TABLE IF EXISTS database_fields;
DROP TABLE IF EXISTS database_settings;

DELETE FROM activities
WHERE kind = 'database';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki', 'lesson', 'workshop'
        ));
