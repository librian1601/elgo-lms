-- name: CreateWikiSettings :one
INSERT INTO wiki_settings (activity_id, first_page_title, locked)
VALUES ($1, $2, $3)
RETURNING activity_id, first_page_title, locked, metadata, created_at, updated_at;

-- name: GetWikiSettings :one
SELECT activity_id, first_page_title, locked, metadata, created_at, updated_at
FROM wiki_settings
WHERE activity_id = $1;

-- name: LockWikiSettings :one
-- Serializes wiki settings changes, page creation, and page deletion.
SELECT activity_id, first_page_title, locked, metadata, created_at, updated_at
FROM wiki_settings
WHERE activity_id = $1
FOR UPDATE;

-- name: ShareWikiSettings :one
-- Lets edits on different pages run side by side while blocking wiki lock changes.
SELECT activity_id, first_page_title, locked, metadata, created_at, updated_at
FROM wiki_settings
WHERE activity_id = $1
FOR SHARE;

-- name: UpdateWikiSettings :one
UPDATE wiki_settings
SET first_page_title = $2,
    locked = $3,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, first_page_title, locked, metadata, created_at, updated_at;

-- name: ListWikiPages :many
SELECT id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at
FROM wiki_pages
WHERE activity_id = $1
ORDER BY is_home DESC, lower(title) ASC, id ASC;

-- name: CountWikiPages :one
SELECT COUNT(*)
FROM wiki_pages
WHERE activity_id = $1;

-- name: GetWikiPage :one
SELECT id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at
FROM wiki_pages
WHERE id = $1 AND activity_id = $2;

-- name: LockWikiPage :one
SELECT id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at
FROM wiki_pages
WHERE id = $1 AND activity_id = $2
FOR UPDATE;

-- name: WikiSlugTaken :one
SELECT EXISTS (
    SELECT 1
    FROM wiki_pages
    WHERE activity_id = @activity_id
      AND slug = @slug
      AND id <> @except_id
);

-- name: CreateWikiPage :one
INSERT INTO wiki_pages (id, activity_id, slug, title, is_home, current_version_number, locked, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at;

-- name: UpdateWikiPageVersion :one
UPDATE wiki_pages
SET title = $3,
    current_version_number = $4,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at;

-- name: SetWikiPageLocked :one
UPDATE wiki_pages
SET locked = $3,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, slug, title, is_home, current_version_number, locked, created_by, metadata, created_at, updated_at;

-- name: DeleteWikiPage :execrows
DELETE FROM wiki_pages
WHERE id = $1 AND activity_id = $2;

-- name: CreateWikiPageVersion :one
INSERT INTO wiki_page_versions (id, page_id, version_number, content_html, edit_summary, author_id)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, page_id, version_number, content_html, edit_summary, author_id, metadata, created_at;

-- name: ListWikiPageVersions :many
SELECT id, page_id, version_number, edit_summary, author_id,
       char_length(content_html)::int4 AS content_length,
       metadata, created_at
FROM wiki_page_versions
WHERE page_id = $1
ORDER BY version_number DESC;

-- name: GetWikiPageVersion :one
SELECT id, page_id, version_number, content_html, edit_summary, author_id, metadata, created_at
FROM wiki_page_versions
WHERE page_id = $1 AND version_number = $2;
