-- name: GetInstitutionSetting :one
SELECT key, payload, metadata, updated_by, created_at, updated_at
FROM institution_settings
WHERE key = $1;

-- name: UpsertInstitutionSetting :one
INSERT INTO institution_settings (key, payload, metadata, updated_by, updated_at)
VALUES ($1, $2, $3, $4, NOW())
ON CONFLICT (key) DO UPDATE
SET payload = EXCLUDED.payload,
    metadata = EXCLUDED.metadata,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
RETURNING key, payload, metadata, updated_by, created_at, updated_at;

-- name: DeleteInstitutionSetting :one
DELETE FROM institution_settings
WHERE key = $1
RETURNING key, payload, metadata, updated_by, created_at, updated_at;
