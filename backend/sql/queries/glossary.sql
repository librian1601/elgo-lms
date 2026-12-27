-- name: CreateGlossarySettings :one
INSERT INTO glossary_settings (activity_id, require_approval, allow_student_entries, allow_duplicate_concepts)
VALUES ($1, $2, $3, $4)
RETURNING activity_id, require_approval, allow_student_entries, allow_duplicate_concepts, metadata, created_at, updated_at;

-- name: GetGlossarySettings :one
SELECT activity_id, require_approval, allow_student_entries, allow_duplicate_concepts, metadata, created_at, updated_at
FROM glossary_settings
WHERE activity_id = $1;

-- name: LockGlossarySettings :one
-- Entries are written one at a time, so that two of them cannot take the same
-- concept at once.
SELECT activity_id, require_approval, allow_student_entries, allow_duplicate_concepts, metadata, created_at, updated_at
FROM glossary_settings
WHERE activity_id = $1
FOR UPDATE;

-- name: UpdateGlossarySettings :one
UPDATE glossary_settings
SET require_approval = $2,
    allow_student_entries = $3,
    allow_duplicate_concepts = $4,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, require_approval, allow_student_entries, allow_duplicate_concepts, metadata, created_at, updated_at;

-- name: CreateGlossaryEntry :one
INSERT INTO glossary_entries (
    id, activity_id, author_id, concept, definition_html, definition_text, aliases, status, approved_by, approved_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id, activity_id, author_id, concept, definition_html, definition_text, aliases, status,
          approved_by, approved_at, metadata, created_at, updated_at;

-- name: GetGlossaryEntry :one
SELECT id, activity_id, author_id, concept, definition_html, definition_text, aliases, status,
       approved_by, approved_at, metadata, created_at, updated_at
FROM glossary_entries
WHERE id = $1 AND activity_id = $2;

-- name: UpdateGlossaryEntry :one
UPDATE glossary_entries
SET concept = $3,
    definition_html = $4,
    definition_text = $5,
    aliases = $6,
    status = $7,
    approved_by = $8,
    approved_at = $9,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, author_id, concept, definition_html, definition_text, aliases, status,
          approved_by, approved_at, metadata, created_at, updated_at;

-- name: DeleteGlossaryEntry :execrows
DELETE FROM glossary_entries
WHERE id = $1 AND activity_id = $2;

-- name: GlossaryConceptTaken :one
SELECT EXISTS (
    SELECT 1
    FROM glossary_entries
    WHERE activity_id = @activity_id
      AND lower(concept) = lower(@concept::text)
      AND id <> @except_id
);

-- name: ListGlossaryEntries :many
-- viewer_id limits pending entries to those of one author; null shows them all.
-- pattern is an escaped ILIKE pattern. letter is A to Z, or # for every concept
-- that starts with something else.
SELECT id, activity_id, author_id, concept, definition_html, definition_text, aliases, status,
       approved_by, approved_at, metadata, created_at, updated_at
FROM glossary_entries
WHERE activity_id = @activity_id
  AND (status = 'approved' OR sqlc.narg(viewer_id)::uuid IS NULL OR author_id = sqlc.narg(viewer_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(pattern)::text IS NULL
       OR concept ILIKE sqlc.narg(pattern)::text
       OR definition_text ILIKE sqlc.narg(pattern)::text
       OR EXISTS (SELECT 1 FROM unnest(aliases) AS names(alias) WHERE names.alias ILIKE sqlc.narg(pattern)::text))
  AND (sqlc.narg(letter)::text IS NULL
       OR upper(left(concept, 1)) = sqlc.narg(letter)::text
       OR (sqlc.narg(letter)::text = '#' AND upper(left(concept, 1)) COLLATE "C" NOT BETWEEN 'A' AND 'Z'))
ORDER BY lower(concept) ASC, id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountGlossaryEntries :one
SELECT COUNT(*)
FROM glossary_entries
WHERE activity_id = @activity_id
  AND (status = 'approved' OR sqlc.narg(viewer_id)::uuid IS NULL OR author_id = sqlc.narg(viewer_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
  AND (sqlc.narg(pattern)::text IS NULL
       OR concept ILIKE sqlc.narg(pattern)::text
       OR definition_text ILIKE sqlc.narg(pattern)::text
       OR EXISTS (SELECT 1 FROM unnest(aliases) AS names(alias) WHERE names.alias ILIKE sqlc.narg(pattern)::text))
  AND (sqlc.narg(letter)::text IS NULL
       OR upper(left(concept, 1)) = sqlc.narg(letter)::text
       OR (sqlc.narg(letter)::text = '#' AND upper(left(concept, 1)) COLLATE "C" NOT BETWEEN 'A' AND 'Z'));

-- name: CountGlossaryEntriesByStatus :one
SELECT COUNT(*) FILTER (WHERE status = 'approved') AS approved,
       COUNT(*) FILTER (WHERE status = 'pending') AS pending
FROM glossary_entries
WHERE activity_id = @activity_id
  AND (status = 'approved' OR sqlc.narg(viewer_id)::uuid IS NULL OR author_id = sqlc.narg(viewer_id)::uuid);
