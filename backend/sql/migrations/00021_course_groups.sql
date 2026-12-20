-- P3-04: Course groups. course_groups and course_group_members belong to the
-- course module; forum_threads.group_id lets the forum module scope a
-- discussion to one group of the course while the course's group_mode is
-- separate or visible (NULL: every participant of the course sees it).
--
-- created_by and course_group_members.user_id hold iam user ids without a
-- foreign key: users are only soft deleted, and the course module resolves
-- people through iam. Unenrolling a user removes their memberships in the
-- same transaction.

-- +goose Up
CREATE TABLE course_groups (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (btrim(name) <> ''),
    id_number TEXT CHECK (id_number IS NULL OR btrim(id_number) <> ''),
    description TEXT NOT NULL DEFAULT '',
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by UUID,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX uq_course_groups_name_active
    ON course_groups (course_id, LOWER(name))
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX uq_course_groups_id_number_active
    ON course_groups (course_id, LOWER(id_number))
    WHERE deleted_at IS NULL AND id_number IS NOT NULL;

-- The cascade from courses also has to find soft deleted rows.
CREATE INDEX idx_course_groups_course_id
    ON course_groups (course_id);

CREATE TABLE course_group_members (
    group_id UUID NOT NULL REFERENCES course_groups(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, user_id)
);

CREATE INDEX idx_course_group_members_user_id
    ON course_group_members (user_id);

ALTER TABLE forum_threads
    ADD COLUMN group_id UUID REFERENCES course_groups(id) ON DELETE SET NULL;

CREATE INDEX idx_forum_threads_group_id
    ON forum_threads (group_id)
    WHERE group_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_forum_threads_group_id;

ALTER TABLE forum_threads
    DROP COLUMN IF EXISTS group_id;

DROP TABLE IF EXISTS course_group_members;
DROP TABLE IF EXISTS course_groups;
