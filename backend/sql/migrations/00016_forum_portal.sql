-- M6B-04: Forum activity (activity_forums, forum_threads, forum_posts) and the
-- public portal content of the site module (announcements and agenda).
--
-- author_id and created_by hold iam user ids without a foreign key: the forum
-- and site modules resolve people through iam, and users are only soft deleted.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book', 'forum'));

CREATE TABLE activity_forums (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    forum_type TEXT NOT NULL DEFAULT 'general' CHECK (forum_type IN ('general', 'announcements')),
    allow_student_threads BOOLEAN NOT NULL DEFAULT TRUE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE forum_threads (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    author_id UUID NOT NULL,
    title TEXT NOT NULL,
    body_html TEXT NOT NULL,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    locked BOOLEAN NOT NULL DEFAULT FALSE,
    reply_count INT NOT NULL DEFAULT 0 CHECK (reply_count >= 0),
    last_activity_at TIMESTAMPTZ NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_forum_threads_listing
    ON forum_threads (activity_id, pinned DESC, last_activity_at DESC, id DESC)
    WHERE deleted_at IS NULL;

-- The cascade from activities also has to find soft deleted rows.
CREATE INDEX idx_forum_threads_activity_id
    ON forum_threads (activity_id);

CREATE TABLE forum_posts (
    id UUID PRIMARY KEY,
    thread_id UUID NOT NULL REFERENCES forum_threads(id) ON DELETE CASCADE,
    parent_post_id UUID,
    author_id UUID NOT NULL,
    body_html TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    UNIQUE (thread_id, id),
    -- A reply can only answer a post of its own thread.
    FOREIGN KEY (thread_id, parent_post_id) REFERENCES forum_posts (thread_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_forum_posts_thread_created
    ON forum_posts (thread_id, created_at, id);

CREATE INDEX idx_forum_posts_parent
    ON forum_posts (thread_id, parent_post_id)
    WHERE parent_post_id IS NOT NULL;

CREATE TABLE portal_announcements (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    body_html TEXT NOT NULL,
    published BOOLEAN NOT NULL DEFAULT TRUE,
    pinned BOOLEAN NOT NULL DEFAULT FALSE,
    published_at TIMESTAMPTZ,
    created_by UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX idx_portal_announcements_listing
    ON portal_announcements (pinned DESC, (COALESCE(published_at, created_at)) DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE portal_agenda_items (
    id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ,
    location TEXT NOT NULL DEFAULT '',
    published BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_portal_agenda_items_range CHECK (ends_at IS NULL OR ends_at >= starts_at)
);

CREATE INDEX idx_portal_agenda_items_starts_at
    ON portal_agenda_items (starts_at, id)
    WHERE deleted_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS portal_agenda_items;
DROP TABLE IF EXISTS portal_announcements;
DROP TABLE IF EXISTS forum_posts;
DROP TABLE IF EXISTS forum_threads;
DROP TABLE IF EXISTS activity_forums;

DELETE FROM activities
WHERE kind = 'forum';

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book'));
