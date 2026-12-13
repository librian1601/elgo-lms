-- Queries of the site module: its settings row and the public portal content
-- (portal_announcements, portal_agenda_items).
--
-- The site module owns exactly one row of the keyed institution_settings
-- table. The key is fixed in every query so this module can never read or
-- overwrite another module's row (such as the theme's 'active_theme').

-- name: GetSiteSettings :one
SELECT key, payload, metadata, updated_by, created_at, updated_at
FROM institution_settings
WHERE key = 'site_settings';

-- name: UpsertSiteSettings :one
INSERT INTO institution_settings (key, payload, metadata, updated_by, updated_at)
VALUES ('site_settings', $1, $2, $3, NOW())
ON CONFLICT (key) DO UPDATE
SET payload = EXCLUDED.payload,
    metadata = EXCLUDED.metadata,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
RETURNING key, payload, metadata, updated_by, created_at, updated_at;

-- name: CreatePortalAnnouncement :one
INSERT INTO portal_announcements (id, title, body_html, published, pinned, published_at, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, title, body_html, published, pinned, published_at, created_by, created_at, updated_at;

-- name: LockPortalAnnouncement :one
SELECT id, title, body_html, published, pinned, published_at, created_by, created_at, updated_at
FROM portal_announcements
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE;

-- name: ListPortalAnnouncements :many
SELECT id, title, body_html, published, pinned, published_at, created_by, created_at, updated_at
FROM portal_announcements
WHERE deleted_at IS NULL
  AND (published OR sqlc.arg(include_unpublished)::boolean)
ORDER BY pinned DESC, COALESCE(published_at, created_at) DESC, id DESC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountPortalAnnouncements :one
SELECT COUNT(*)
FROM portal_announcements
WHERE deleted_at IS NULL
  AND (published OR sqlc.arg(include_unpublished)::boolean);

-- name: UpdatePortalAnnouncement :one
UPDATE portal_announcements
SET title = $2,
    body_html = $3,
    published = $4,
    pinned = $5,
    published_at = $6,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, title, body_html, published, pinned, published_at, created_by, created_at, updated_at;

-- name: SoftDeletePortalAnnouncement :execrows
UPDATE portal_announcements
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: CreatePortalAgendaItem :one
INSERT INTO portal_agenda_items (id, title, description, starts_at, ends_at, location, published, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at;

-- name: LockPortalAgendaItem :one
SELECT id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at
FROM portal_agenda_items
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE;

-- upcoming_after, when set, leaves out the items that ended before it.
-- name: ListPortalAgendaItems :many
SELECT id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at
FROM portal_agenda_items
WHERE deleted_at IS NULL
  AND (published OR sqlc.arg(include_unpublished)::boolean)
  AND (sqlc.narg(upcoming_after)::timestamptz IS NULL
       OR COALESCE(ends_at, starts_at) >= sqlc.narg(upcoming_after)::timestamptz)
ORDER BY starts_at ASC, id ASC
LIMIT sqlc.arg(page_limit) OFFSET sqlc.arg(page_offset);

-- name: CountPortalAgendaItems :one
SELECT COUNT(*)
FROM portal_agenda_items
WHERE deleted_at IS NULL
  AND (published OR sqlc.arg(include_unpublished)::boolean)
  AND (sqlc.narg(upcoming_after)::timestamptz IS NULL
       OR COALESCE(ends_at, starts_at) >= sqlc.narg(upcoming_after)::timestamptz);

-- name: UpdatePortalAgendaItem :one
UPDATE portal_agenda_items
SET title = $2,
    description = $3,
    starts_at = $4,
    ends_at = $5,
    location = $6,
    published = $7,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at;

-- name: SoftDeletePortalAgendaItem :execrows
UPDATE portal_agenda_items
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;
