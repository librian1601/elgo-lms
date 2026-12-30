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

-- Dynamic Language Packs (owned by modules/site)

-- name: ListLanguagePacks :many
SELECT code, name, native_name, bcp47, dir, is_enabled, key_count, version, updated_by, created_at, updated_at
FROM language_packs
ORDER BY code ASC;

-- name: ListEnabledLanguagePacks :many
SELECT code, name, native_name, bcp47, dir, is_enabled, key_count, version, updated_by, created_at, updated_at
FROM language_packs
WHERE is_enabled = TRUE
ORDER BY code ASC;

-- name: GetLanguagePack :one
SELECT code, name, native_name, bcp47, dir, is_enabled, messages, key_count, version, updated_by, created_at, updated_at
FROM language_packs
WHERE code = $1;

-- name: LockLanguagePack :one
SELECT code, name, native_name, bcp47, dir, is_enabled, messages, key_count, version, updated_by, created_at, updated_at
FROM language_packs
WHERE code = $1
FOR UPDATE;

-- name: UpsertLanguagePack :one
INSERT INTO language_packs (code, name, native_name, bcp47, dir, is_enabled, messages, key_count, version, metadata, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, '{}'::jsonb, $9, NOW())
ON CONFLICT (code) DO UPDATE
SET name        = EXCLUDED.name,
    native_name = EXCLUDED.native_name,
    bcp47       = EXCLUDED.bcp47,
    dir         = EXCLUDED.dir,
    is_enabled  = EXCLUDED.is_enabled,
    messages    = EXCLUDED.messages,
    key_count   = EXCLUDED.key_count,
    version     = language_packs.version + 1,
    updated_by  = EXCLUDED.updated_by,
    updated_at  = NOW()
RETURNING code, name, native_name, bcp47, dir, is_enabled, key_count, version, updated_by, created_at, updated_at;

-- name: UpdateLanguagePackMeta :one
UPDATE language_packs
SET name        = $2,
    native_name = $3,
    bcp47       = $4,
    dir         = $5,
    is_enabled  = $6,
    version     = version + 1,
    updated_by  = $7,
    updated_at  = NOW()
WHERE code = $1
RETURNING code, name, native_name, bcp47, dir, is_enabled, key_count, version, updated_by, created_at, updated_at;

-- name: DeleteLanguagePack :execrows
DELETE FROM language_packs
WHERE code = $1;

-- Admin-editable Legal Pages (owned by modules/site)

-- name: GetLegalPage :one
SELECT slug, title_id, title_en, content_html_id, content_html_en, updated_by, updated_at
FROM site_legal_pages
WHERE slug = $1;

-- name: ListLegalPages :many
SELECT slug, title_id, title_en, content_html_id, content_html_en, updated_by, updated_at
FROM site_legal_pages
ORDER BY CASE slug WHEN 'privacy' THEN 0 ELSE 1 END, slug ASC;

-- name: UpdateLegalPage :one
UPDATE site_legal_pages
SET title_id        = $2,
    title_en        = $3,
    content_html_id = $4,
    content_html_en = $5,
    updated_by      = $6,
    updated_at      = NOW()
WHERE slug = $1
RETURNING slug, title_id, title_en, content_html_id, content_html_en, updated_by, updated_at;

-- Dynamic Academic Term settings (owned by modules/site, migration v43)

-- name: GetSiteAcademicTerm :one
SELECT academic_term_name, academic_term_start_date, academic_term_end_date,
       academic_term_active, academic_term_visible, updated_by, updated_at
FROM site_settings
WHERE id = TRUE;

-- name: UpsertSiteAcademicTerm :one
INSERT INTO site_settings (
    id, academic_term_name, academic_term_start_date, academic_term_end_date,
    academic_term_active, academic_term_visible, metadata, updated_by, updated_at
)
VALUES (
    TRUE, @academic_term_name, @academic_term_start_date, @academic_term_end_date,
    @academic_term_active, @academic_term_visible, '{}'::jsonb, @updated_by, NOW()
)
ON CONFLICT (id) DO UPDATE
SET academic_term_name       = EXCLUDED.academic_term_name,
    academic_term_start_date = EXCLUDED.academic_term_start_date,
    academic_term_end_date   = EXCLUDED.academic_term_end_date,
    academic_term_active     = EXCLUDED.academic_term_active,
    academic_term_visible    = EXCLUDED.academic_term_visible,
    updated_by               = EXCLUDED.updated_by,
    updated_at               = NOW()
RETURNING academic_term_name, academic_term_start_date, academic_term_end_date,
          academic_term_active, academic_term_visible, updated_by, updated_at;

-- Calendar & Notification helper reads (owned by modules/site)

-- name: ListPortalAgendaItemsInRange :many
SELECT id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at
FROM portal_agenda_items
WHERE deleted_at IS NULL
  AND published = TRUE
  AND starts_at <= @to_at::timestamptz
  AND COALESCE(ends_at, starts_at) >= @from_at::timestamptz
ORDER BY starts_at ASC, id ASC;

-- name: GetPortalAnnouncementByID :one
SELECT id, title, body_html, published, pinned, published_at, created_by, created_at, updated_at
FROM portal_announcements
WHERE id = @id AND deleted_at IS NULL;

-- name: GetPortalAgendaItemByID :one
SELECT id, title, description, starts_at, ends_at, location, published, created_by, created_at, updated_at
FROM portal_agenda_items
WHERE id = @id AND deleted_at IS NULL;

-- Homepage layout (M7-11). Every write names the version it was made from.

-- name: GetHomepageLayout :one
SELECT draft_layout, published_layout, draft_updated_at, published_at, version,
       (draft_layout IS NOT NULL AND draft_layout IS DISTINCT FROM published_layout)::boolean AS has_unpublished_changes
FROM portal_homepage_layouts
WHERE slug = 'home';

-- name: GetPublishedHomepageLayout :one
SELECT published_layout, published_at
FROM portal_homepage_layouts
WHERE slug = 'home';

-- name: SaveHomepageDraft :one
UPDATE portal_homepage_layouts
SET draft_layout     = @layout,
    draft_updated_at = NOW(),
    draft_updated_by = @actor_id,
    version          = version + 1,
    updated_at       = NOW()
WHERE slug = 'home' AND version = @version
RETURNING draft_layout, published_layout, draft_updated_at, published_at, version,
          (draft_layout IS NOT NULL AND draft_layout IS DISTINCT FROM published_layout)::boolean AS has_unpublished_changes;

-- name: PublishHomepageLayout :one
-- The draft became the published layout, so there is no draft any more.
UPDATE portal_homepage_layouts
SET published_layout = @layout,
    published_at     = NOW(),
    published_by     = @actor_id,
    draft_layout     = NULL,
    draft_updated_at = NULL,
    draft_updated_by = NULL,
    version          = version + 1,
    updated_at       = NOW()
WHERE slug = 'home' AND version = @version
RETURNING draft_layout, published_layout, draft_updated_at, published_at, version,
          (draft_layout IS NOT NULL AND draft_layout IS DISTINCT FROM published_layout)::boolean AS has_unpublished_changes;

-- name: ResetHomepageLayout :one
UPDATE portal_homepage_layouts
SET draft_layout     = NULL,
    draft_updated_at = NULL,
    draft_updated_by = NULL,
    published_layout = NULL,
    published_at     = NULL,
    published_by     = NULL,
    version          = version + 1,
    updated_at       = NOW()
WHERE slug = 'home' AND version = @version
RETURNING draft_layout, published_layout, draft_updated_at, published_at, version,
          (draft_layout IS NOT NULL AND draft_layout IS DISTINCT FROM published_layout)::boolean AS has_unpublished_changes;
