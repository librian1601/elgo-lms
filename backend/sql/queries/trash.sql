-- Queries owned by modules/trash: its single trash_settings row.
--
-- The deleted rows themselves belong to the modules that own their tables
-- (course, activity, iam, assignment, quiz), which serve the recycle bin
-- through their repositories; this module never reads them.

-- name: GetTrashSettings :one
SELECT trash_retention_days, updated_by, updated_at
FROM trash_settings
WHERE id;

-- name: UpdateTrashSettings :one
INSERT INTO trash_settings (id, trash_retention_days, updated_by, updated_at)
VALUES (TRUE, @trash_retention_days, @updated_by, NOW())
ON CONFLICT (id) DO UPDATE
SET trash_retention_days = EXCLUDED.trash_retention_days,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
RETURNING trash_retention_days, updated_by, updated_at;
