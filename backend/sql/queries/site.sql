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
