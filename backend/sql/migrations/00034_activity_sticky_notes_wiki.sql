-- M7-01 Wave 2B: Sticky Notes (sticky_notes_settings, sticky_note_columns,
-- sticky_notes, sticky_note_votes) and Wiki (wiki_settings, wiki_pages,
-- wiki_page_versions).
--
-- author_id, user_id and created_by hold iam user ids without a foreign key:
-- both modules resolve people through iam, and users are only soft deleted.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary',
            'sticky_notes', 'wiki'
        ));

CREATE TABLE sticky_notes_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    allow_votes BOOLEAN NOT NULL DEFAULT TRUE,
    anonymous_authors BOOLEAN NOT NULL DEFAULT FALSE,
    max_notes_per_user INT CHECK (max_notes_per_user IS NULL OR max_notes_per_user > 0),
    locked BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE sticky_note_columns (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES sticky_notes_settings(activity_id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    position INT NOT NULL CHECK (position >= 0),
    tone TEXT NOT NULL DEFAULT 'neutral'
        CHECK (tone IN ('neutral', 'accent', 'info', 'success', 'warning')),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sticky_note_columns_activity_pos
    ON sticky_note_columns (activity_id, position, id);

CREATE TABLE sticky_notes (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES sticky_notes_settings(activity_id) ON DELETE CASCADE,
    column_id UUID NOT NULL REFERENCES sticky_note_columns(id) ON DELETE CASCADE,
    author_id UUID NOT NULL,
    body TEXT NOT NULL CHECK (char_length(btrim(body)) > 0),
    position INT NOT NULL CHECK (position >= 0),
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sticky_notes_activity_column_pos
    ON sticky_notes (activity_id, column_id, position, id);

CREATE INDEX idx_sticky_notes_activity_author
    ON sticky_notes (activity_id, author_id);

CREATE TABLE sticky_note_votes (
    note_id UUID NOT NULL REFERENCES sticky_notes(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (note_id, user_id)
);

CREATE INDEX idx_sticky_note_votes_user
    ON sticky_note_votes (user_id, note_id);

CREATE TABLE wiki_settings (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    first_page_title TEXT NOT NULL CHECK (char_length(btrim(first_page_title)) > 0),
    locked BOOLEAN NOT NULL DEFAULT FALSE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE wiki_pages (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES wiki_settings(activity_id) ON DELETE CASCADE,
    slug TEXT NOT NULL CHECK (char_length(btrim(slug)) > 0),
    title TEXT NOT NULL CHECK (char_length(btrim(title)) > 0),
    is_home BOOLEAN NOT NULL DEFAULT FALSE,
    current_version_number INT NOT NULL DEFAULT 1 CHECK (current_version_number >= 1),
    locked BOOLEAN NOT NULL DEFAULT FALSE,
    created_by UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (activity_id, slug)
);

CREATE INDEX idx_wiki_pages_activity_title
    ON wiki_pages (activity_id, is_home DESC, lower(title), id);

CREATE UNIQUE INDEX uq_wiki_pages_activity_home
    ON wiki_pages (activity_id)
    WHERE is_home = TRUE;

CREATE TABLE wiki_page_versions (
    id UUID PRIMARY KEY,
    page_id UUID NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE,
    version_number INT NOT NULL CHECK (version_number >= 1),
    content_html TEXT NOT NULL,
    edit_summary TEXT NOT NULL DEFAULT '',
    author_id UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (page_id, version_number)
);

CREATE INDEX idx_wiki_page_versions_page_num
    ON wiki_page_versions (page_id, version_number DESC);

-- +goose Down
DROP TABLE IF EXISTS wiki_page_versions;
DROP TABLE IF EXISTS wiki_pages;
DROP TABLE IF EXISTS wiki_settings;
DROP TABLE IF EXISTS sticky_note_votes;
DROP TABLE IF EXISTS sticky_notes;
DROP TABLE IF EXISTS sticky_note_columns;
DROP TABLE IF EXISTS sticky_notes_settings;

DELETE FROM activities
WHERE kind IN ('sticky_notes', 'wiki');

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN (
            'resource', 'page', 'assignment', 'quiz', 'text_media', 'folder',
            'book', 'forum', 'choice', 'attendance', 'feedback', 'glossary'
        ));
