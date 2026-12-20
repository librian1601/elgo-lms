-- Queries of the forum module. They touch activity_forums, forum_threads and
-- forum_posts only: the activity row belongs to the activity module, people to
-- iam, enrolments and groups to course, and each is asked through a Go
-- interface.

-- name: CreateForumSettings :one
INSERT INTO activity_forums (activity_id, forum_type, allow_student_threads)
VALUES ($1, $2, $3)
RETURNING activity_id, forum_type, allow_student_threads, created_at, updated_at;

-- name: GetForumSettings :one
SELECT activity_id, forum_type, allow_student_threads, created_at, updated_at
FROM activity_forums
WHERE activity_id = $1;

-- name: UpdateForumSettings :one
UPDATE activity_forums
SET forum_type = $2,
    allow_student_threads = $3,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, forum_type, allow_student_threads, created_at, updated_at;

-- name: ForumThreadsExist :one
SELECT EXISTS (
    SELECT 1 FROM forum_threads
    WHERE activity_id = ANY(sqlc.arg(activity_ids)::uuid[]) AND deleted_at IS NULL
);

-- name: CreateForumThread :one
-- group_id is a group of the forum's course, which the service checked
-- through the course module.
INSERT INTO forum_threads (id, activity_id, author_id, title, body_html, pinned, locked, last_activity_at, group_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW(), sqlc.narg(group_id))
RETURNING id, activity_id, author_id, title, body_html, pinned, locked, reply_count,
    last_activity_at, created_at, updated_at, group_id;

-- name: GetForumThread :one
SELECT id, activity_id, author_id, title, body_html, pinned, locked, reply_count,
    last_activity_at, created_at, updated_at, group_id
FROM forum_threads
WHERE id = $1 AND deleted_at IS NULL;

-- name: LockForumThread :one
SELECT id, activity_id, author_id, title, body_html, pinned, locked, reply_count,
    last_activity_at, created_at, updated_at, group_id
FROM forum_threads
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE;

-- name: ListForumThreads :many
SELECT id, activity_id, author_id, title, body_html, pinned, locked, reply_count,
    last_activity_at, created_at, updated_at, group_id
FROM forum_threads
WHERE activity_id = sqlc.arg(activity_id) AND deleted_at IS NULL
  AND (sqlc.narg(group_id)::uuid IS NULL OR group_id = sqlc.narg(group_id)::uuid)
  AND (NOT sqlc.arg(restrict_to_groups)::bool OR group_id IS NULL
       OR group_id = ANY(sqlc.arg(visible_group_ids)::uuid[]))
ORDER BY pinned DESC, last_activity_at DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountForumThreads :one
SELECT COUNT(*)
FROM forum_threads
WHERE activity_id = sqlc.arg(activity_id) AND deleted_at IS NULL
  AND (sqlc.narg(group_id)::uuid IS NULL OR group_id = sqlc.narg(group_id)::uuid)
  AND (NOT sqlc.arg(restrict_to_groups)::bool OR group_id IS NULL
       OR group_id = ANY(sqlc.arg(visible_group_ids)::uuid[]));

-- name: UpdateForumThread :one
UPDATE forum_threads
SET title = $2,
    body_html = $3,
    pinned = $4,
    locked = $5,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, activity_id, author_id, title, body_html, pinned, locked, reply_count,
    last_activity_at, created_at, updated_at, group_id;

-- name: SoftDeleteForumThread :exec
UPDATE forum_threads
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- Recounts the live replies of a thread after one was added or removed. The
-- caller holds the lock of the thread.
-- name: RefreshForumThreadStats :exec
UPDATE forum_threads t
SET reply_count = (
        SELECT COUNT(*) FROM forum_posts p
        WHERE p.thread_id = t.id AND p.deleted_at IS NULL
    ),
    last_activity_at = GREATEST(t.created_at, COALESCE((
        SELECT MAX(p.created_at) FROM forum_posts p
        WHERE p.thread_id = t.id AND p.deleted_at IS NULL
    ), t.created_at))
WHERE t.id = $1;

-- name: CreateForumPost :one
INSERT INTO forum_posts (id, thread_id, parent_post_id, author_id, body_html)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, thread_id, parent_post_id, author_id, body_html, created_at, updated_at, deleted_at;

-- name: GetForumPost :one
SELECT id, thread_id, parent_post_id, author_id, body_html, created_at, updated_at, deleted_at
FROM forum_posts
WHERE id = $1 AND deleted_at IS NULL;

-- Deleted posts that still have live replies stay in the list, so that the
-- replies keep their place; the service blanks them.
-- name: ListForumPosts :many
SELECT p.id, p.thread_id, p.parent_post_id, p.author_id, p.body_html, p.created_at, p.updated_at, p.deleted_at
FROM forum_posts p
WHERE p.thread_id = $1
  AND (p.deleted_at IS NULL OR EXISTS (
      SELECT 1 FROM forum_posts c
      WHERE c.thread_id = p.thread_id AND c.parent_post_id = p.id AND c.deleted_at IS NULL
  ))
ORDER BY p.created_at ASC, p.id ASC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountForumPosts :one
SELECT COUNT(*)
FROM forum_posts p
WHERE p.thread_id = $1
  AND (p.deleted_at IS NULL OR EXISTS (
      SELECT 1 FROM forum_posts c
      WHERE c.thread_id = p.thread_id AND c.parent_post_id = p.id AND c.deleted_at IS NULL
  ));

-- name: UpdateForumPost :one
UPDATE forum_posts
SET body_html = $2, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, thread_id, parent_post_id, author_id, body_html, created_at, updated_at, deleted_at;

-- name: SoftDeleteForumPost :exec
UPDATE forum_posts
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
