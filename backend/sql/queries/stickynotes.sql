-- name: CreateStickyNotesSettings :one
INSERT INTO sticky_notes_settings (activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked)
VALUES ($1, $2, $3, $4, $5)
RETURNING activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked, metadata, created_at, updated_at;

-- name: GetStickyNotesSettings :one
SELECT activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked, metadata, created_at, updated_at
FROM sticky_notes_settings
WHERE activity_id = $1;

-- name: LockStickyNotesSettings :one
-- Serializes writes on one board so note quotas, column ordering, and lock
-- state remain consistent under concurrent requests.
SELECT activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked, metadata, created_at, updated_at
FROM sticky_notes_settings
WHERE activity_id = $1
FOR UPDATE;

-- name: ShareStickyNotesSettings :one
-- Allows concurrent votes while blocking board lock or setting changes.
SELECT activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked, metadata, created_at, updated_at
FROM sticky_notes_settings
WHERE activity_id = $1
FOR SHARE;

-- name: UpdateStickyNotesSettings :one
UPDATE sticky_notes_settings
SET allow_votes = $2,
    anonymous_authors = $3,
    max_notes_per_user = $4,
    locked = $5,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, allow_votes, anonymous_authors, max_notes_per_user, locked, metadata, created_at, updated_at;

-- name: ListStickyNoteColumns :many
SELECT id, activity_id, title, position, tone, metadata, created_at, updated_at
FROM sticky_note_columns
WHERE activity_id = $1
ORDER BY position ASC, id ASC;

-- name: GetStickyNoteColumn :one
SELECT id, activity_id, title, position, tone, metadata, created_at, updated_at
FROM sticky_note_columns
WHERE id = $1 AND activity_id = $2;

-- name: CountStickyNoteColumns :one
SELECT COUNT(*)
FROM sticky_note_columns
WHERE activity_id = $1;

-- name: CreateStickyNoteColumn :one
-- Appends a column. The caller holds LockStickyNotesSettings.
INSERT INTO sticky_note_columns (id, activity_id, title, position, tone)
SELECT @id, @activity_id, @title,
       (SELECT COALESCE(MAX(c.position) + 1, 0) FROM sticky_note_columns AS c WHERE c.activity_id = @activity_id)::int4,
       @tone
RETURNING id, activity_id, title, position, tone, metadata, created_at, updated_at;

-- name: UpdateStickyNoteColumn :one
UPDATE sticky_note_columns
SET title = $3,
    tone = $4,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, title, position, tone, metadata, created_at, updated_at;

-- name: DeleteStickyNoteColumn :one
DELETE FROM sticky_note_columns
WHERE id = $1 AND activity_id = $2
RETURNING position;

-- name: CloseStickyNoteColumnGap :exec
UPDATE sticky_note_columns
SET position = position - 1,
    updated_at = NOW()
WHERE activity_id = $1 AND position > $2;

-- name: ReorderStickyNoteColumns :execrows
UPDATE sticky_note_columns
SET position = array_position(@column_ids::uuid[], id) - 1,
    updated_at = NOW()
WHERE activity_id = @activity_id AND id = ANY(@column_ids::uuid[]);

-- name: ListStickyNotesWithVotes :many
WITH vote_stats AS (
    SELECT v.note_id,
           COUNT(*)::int4 AS vote_count,
           BOOL_OR(v.user_id = @viewer_id)::bool AS my_voted
    FROM sticky_note_votes AS v
    JOIN sticky_notes AS n ON n.id = v.note_id
    WHERE n.activity_id = @activity_id
    GROUP BY v.note_id
)
SELECT n.id, n.activity_id, n.column_id, n.author_id, n.body, n.position,
       n.metadata, n.created_at, n.updated_at,
       COALESCE(vs.vote_count, 0)::int4 AS vote_count,
       COALESCE(vs.my_voted, FALSE)::bool AS my_voted
FROM sticky_notes AS n
LEFT JOIN vote_stats AS vs ON vs.note_id = n.id
WHERE n.activity_id = @activity_id
ORDER BY n.column_id ASC, n.position ASC, n.id ASC;

-- name: GetStickyNote :one
SELECT id, activity_id, column_id, author_id, body, position, metadata, created_at, updated_at
FROM sticky_notes
WHERE id = $1 AND activity_id = $2;

-- name: LockStickyNote :one
SELECT id, activity_id, column_id, author_id, body, position, metadata, created_at, updated_at
FROM sticky_notes
WHERE id = $1 AND activity_id = $2
FOR UPDATE;

-- name: CountUserStickyNotes :one
SELECT COUNT(*)
FROM sticky_notes
WHERE activity_id = $1 AND author_id = $2;

-- name: CreateStickyNote :one
-- Appends a note inside column_id. The caller holds LockStickyNotesSettings.
INSERT INTO sticky_notes (id, activity_id, column_id, author_id, body, position)
SELECT @id, @activity_id, @column_id, @author_id, @body,
       (SELECT COALESCE(MAX(n.position) + 1, 0) FROM sticky_notes AS n WHERE n.activity_id = @activity_id AND n.column_id = @column_id)::int4
RETURNING id, activity_id, column_id, author_id, body, position, metadata, created_at, updated_at;

-- name: UpdateStickyNoteBody :one
UPDATE sticky_notes
SET body = $3,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, column_id, author_id, body, position, metadata, created_at, updated_at;

-- name: MoveStickyNote :one
-- Moves a note to the end of target column_id. The caller holds LockStickyNotesSettings.
UPDATE sticky_notes
SET body = @body,
    column_id = @column_id,
    position = (SELECT COALESCE(MAX(n.position) + 1, 0) FROM sticky_notes AS n WHERE n.activity_id = @activity_id AND n.column_id = @column_id AND n.id <> @id)::int4,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, column_id, author_id, body, position, metadata, created_at, updated_at;

-- name: DeleteStickyNote :one
DELETE FROM sticky_notes
WHERE id = $1 AND activity_id = $2
RETURNING column_id, position;

-- name: CloseStickyNoteGap :exec
UPDATE sticky_notes
SET position = position - 1,
    updated_at = NOW()
WHERE activity_id = $1 AND column_id = $2 AND position > $3;

-- name: GetStickyNoteVoteStats :one
SELECT COUNT(*)::int4 AS vote_count,
       COALESCE(BOOL_OR(user_id = @viewer_id), FALSE)::bool AS my_voted
FROM sticky_note_votes
WHERE note_id = @note_id;

-- name: AddStickyNoteVote :execrows
INSERT INTO sticky_note_votes (note_id, user_id)
VALUES ($1, $2)
ON CONFLICT (note_id, user_id) DO NOTHING;

-- name: DeleteStickyNoteVote :execrows
DELETE FROM sticky_note_votes
WHERE note_id = $1 AND user_id = $2;

-- name: CountStickyNoteVotes :one
SELECT COUNT(*)::int4
FROM sticky_note_votes
WHERE note_id = $1;
