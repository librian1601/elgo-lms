-- Queries for internal/modules/database.
-- Only database_settings, database_fields, database_entries, and
-- database_entry_values are touched here; cross-module data flows through Go
-- interfaces.

-- name: CreateDatabaseSettings :one
INSERT INTO database_settings (
    activity_id,
    require_approval,
    allow_student_entries,
    max_entries_per_user,
    open_at,
    close_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING
    activity_id,
    require_approval,
    allow_student_entries,
    max_entries_per_user,
    open_at,
    close_at,
    created_at,
    updated_at;

-- name: GetDatabaseSettings :one
SELECT
    activity_id,
    require_approval,
    allow_student_entries,
    max_entries_per_user,
    open_at,
    close_at,
    created_at,
    updated_at
FROM database_settings
WHERE activity_id = $1;

-- name: LockDatabaseSettings :one
SELECT
    activity_id,
    require_approval,
    allow_student_entries,
    max_entries_per_user,
    open_at,
    close_at,
    created_at,
    updated_at
FROM database_settings
WHERE activity_id = $1
FOR UPDATE;

-- name: UpdateDatabaseSettings :one
UPDATE database_settings
SET
    require_approval = $2,
    allow_student_entries = $3,
    max_entries_per_user = $4,
    open_at = $5,
    close_at = $6,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING
    activity_id,
    require_approval,
    allow_student_entries,
    max_entries_per_user,
    open_at,
    close_at,
    created_at,
    updated_at;

-- name: ListDatabaseFields :many
SELECT
    f.id,
    f.activity_id,
    f.position,
    f.name,
    f.field_type,
    f.description,
    f.required,
    f.show_in_list,
    f.options,
    f.created_at,
    f.updated_at,
    EXISTS (
        SELECT 1
        FROM database_entry_values v
        WHERE v.field_id = f.id
    ) AS locked
FROM database_fields f
WHERE f.activity_id = $1
ORDER BY f.position ASC, f.id ASC;

-- name: GetDatabaseField :one
SELECT
    f.id,
    f.activity_id,
    f.position,
    f.name,
    f.field_type,
    f.description,
    f.required,
    f.show_in_list,
    f.options,
    f.created_at,
    f.updated_at,
    EXISTS (
        SELECT 1
        FROM database_entry_values v
        WHERE v.field_id = f.id
    ) AS locked
FROM database_fields f
WHERE f.activity_id = $1 AND f.id = $2;

-- name: NextDatabaseFieldPosition :one
SELECT COALESCE(MAX(position) + 1, 0)::int AS next_pos
FROM database_fields
WHERE activity_id = $1;

-- name: DatabaseFieldNameTaken :one
SELECT EXISTS (
    SELECT 1
    FROM database_fields
    WHERE activity_id = $1
      AND LOWER(btrim(name)) = LOWER(btrim(sqlc.arg(name)::text))
      AND id <> sqlc.arg(except_id)::uuid
) AS taken;

-- name: DatabaseFieldHasValues :one
SELECT EXISTS (
    SELECT 1
    FROM database_entry_values
    WHERE field_id = $1
) AS has_values;

-- name: CreateDatabaseField :one
INSERT INTO database_fields (
    id,
    activity_id,
    position,
    name,
    field_type,
    description,
    required,
    show_in_list,
    options
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING
    id,
    activity_id,
    position,
    name,
    field_type,
    description,
    required,
    show_in_list,
    options,
    created_at,
    updated_at;

-- name: UpdateDatabaseField :one
UPDATE database_fields
SET
    name = $3,
    field_type = $4,
    description = $5,
    required = $6,
    show_in_list = $7,
    options = $8,
    updated_at = NOW()
WHERE activity_id = $1 AND id = $2
RETURNING
    id,
    activity_id,
    position,
    name,
    field_type,
    description,
    required,
    show_in_list,
    options,
    created_at,
    updated_at;

-- name: UpdateDatabaseFieldPosition :exec
UPDATE database_fields
SET
    position = $3,
    updated_at = NOW()
WHERE activity_id = $1 AND id = $2;

-- name: ListDatabaseFieldStorageKeys :many
SELECT file_key
FROM database_entry_values
WHERE field_id = $1
  AND file_key IS NOT NULL;

-- name: DeleteDatabaseField :execrows
DELETE FROM database_fields
WHERE activity_id = $1 AND id = $2;

-- name: CountDatabaseEntriesSummary :one
SELECT
    COUNT(*) FILTER (WHERE status = 'approved')::bigint AS approved_count,
    COUNT(*) FILTER (
        WHERE status = 'pending'
          AND (sqlc.arg(include_all_pending)::bool OR author_id = sqlc.arg(viewer_id)::uuid)
    )::bigint AS pending_count,
    COUNT(*) FILTER (WHERE author_id = sqlc.arg(viewer_id)::uuid)::bigint AS my_entries_count
FROM database_entries
WHERE activity_id = $1;

-- name: CountUserDatabaseEntries :one
SELECT COUNT(*)::bigint AS total
FROM database_entries
WHERE activity_id = $1 AND author_id = $2;

-- name: CreateDatabaseEntry :one
INSERT INTO database_entries (
    id,
    activity_id,
    author_id,
    status,
    approved_by,
    approved_at
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING
    id,
    activity_id,
    author_id,
    status,
    approved_by,
    approved_at,
    created_at,
    updated_at;

-- name: GetDatabaseEntry :one
SELECT
    id,
    activity_id,
    author_id,
    status,
    approved_by,
    approved_at,
    created_at,
    updated_at
FROM database_entries
WHERE activity_id = $1 AND id = $2;

-- name: UpdateDatabaseEntry :one
UPDATE database_entries
SET
    status = $3,
    approved_by = $4,
    approved_at = $5,
    updated_at = NOW()
WHERE activity_id = $1 AND id = $2
RETURNING
    id,
    activity_id,
    author_id,
    status,
    approved_by,
    approved_at,
    created_at,
    updated_at;

-- name: DeleteDatabaseEntry :execrows
DELETE FROM database_entries
WHERE activity_id = $1 AND id = $2;

-- name: CountFilteredDatabaseEntries :one
SELECT COUNT(*)::bigint AS total
FROM database_entries e
WHERE e.activity_id = sqlc.arg(activity_id)::uuid
  AND (
      sqlc.arg(include_all_pending)::bool
      OR e.status = 'approved'
      OR e.author_id = sqlc.arg(viewer_id)::uuid
  )
  AND (
      sqlc.arg(status_filter)::text = ''
      OR e.status = sqlc.arg(status_filter)::text
  )
  AND (
      sqlc.arg(search_pattern)::text = ''
      OR EXISTS (
          SELECT 1
          FROM database_entry_values v
          JOIN database_fields f ON f.id = v.field_id
          WHERE v.entry_id = e.id
            AND (
                COALESCE(v.value_text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.file_name, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.value_json::text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.value_number::text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(to_char(v.value_date, 'YYYY-MM-DD'), '') ILIKE sqlc.arg(search_pattern)::text
                OR f.name ILIKE sqlc.arg(search_pattern)::text
            )
      )
  )
  AND (
      sqlc.arg(filter_field_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid
      OR sqlc.arg(filter_value)::text = ''
      OR EXISTS (
          SELECT 1
          FROM database_entry_values fv
          WHERE fv.entry_id = e.id
            AND fv.field_id = sqlc.arg(filter_field_id)::uuid
            AND (
                LOWER(COALESCE(fv.value_text, '')) = LOWER(sqlc.arg(filter_value)::text)
                OR (
                    fv.value_bool IS NOT NULL
                    AND (
                        (LOWER(sqlc.arg(filter_value)::text) = 'true' AND fv.value_bool = TRUE)
                        OR (LOWER(sqlc.arg(filter_value)::text) = 'false' AND fv.value_bool = FALSE)
                    )
                )
                OR (
                    fv.value_json IS NOT NULL
                    AND jsonb_typeof(fv.value_json) = 'array'
                    AND EXISTS (
                        SELECT 1
                        FROM jsonb_array_elements_text(fv.value_json) AS opt
                        WHERE LOWER(opt) = LOWER(sqlc.arg(filter_value)::text)
                    )
                )
            )
      )
  );

-- name: ListFilteredDatabaseEntries :many
SELECT
    e.id,
    e.activity_id,
    e.author_id,
    e.status,
    e.approved_by,
    e.approved_at,
    e.created_at,
    e.updated_at
FROM database_entries e
LEFT JOIN database_entry_values sv
    ON sv.entry_id = e.id
   AND sv.field_id = sqlc.arg(sort_field_id)::uuid
WHERE e.activity_id = sqlc.arg(activity_id)::uuid
  AND (
      sqlc.arg(include_all_pending)::bool
      OR e.status = 'approved'
      OR e.author_id = sqlc.arg(viewer_id)::uuid
  )
  AND (
      sqlc.arg(status_filter)::text = ''
      OR e.status = sqlc.arg(status_filter)::text
  )
  AND (
      sqlc.arg(search_pattern)::text = ''
      OR EXISTS (
          SELECT 1
          FROM database_entry_values v
          JOIN database_fields f ON f.id = v.field_id
          WHERE v.entry_id = e.id
            AND (
                COALESCE(v.value_text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.file_name, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.value_json::text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(v.value_number::text, '') ILIKE sqlc.arg(search_pattern)::text
                OR COALESCE(to_char(v.value_date, 'YYYY-MM-DD'), '') ILIKE sqlc.arg(search_pattern)::text
                OR f.name ILIKE sqlc.arg(search_pattern)::text
            )
      )
  )
  AND (
      sqlc.arg(filter_field_id)::uuid = '00000000-0000-0000-0000-000000000000'::uuid
      OR sqlc.arg(filter_value)::text = ''
      OR EXISTS (
          SELECT 1
          FROM database_entry_values fv
          WHERE fv.entry_id = e.id
            AND fv.field_id = sqlc.arg(filter_field_id)::uuid
            AND (
                LOWER(COALESCE(fv.value_text, '')) = LOWER(sqlc.arg(filter_value)::text)
                OR (
                    fv.value_bool IS NOT NULL
                    AND (
                        (LOWER(sqlc.arg(filter_value)::text) = 'true' AND fv.value_bool = TRUE)
                        OR (LOWER(sqlc.arg(filter_value)::text) = 'false' AND fv.value_bool = FALSE)
                    )
                )
                OR (
                    fv.value_json IS NOT NULL
                    AND jsonb_typeof(fv.value_json) = 'array'
                    AND EXISTS (
                        SELECT 1
                        FROM jsonb_array_elements_text(fv.value_json) AS opt
                        WHERE LOWER(opt) = LOWER(sqlc.arg(filter_value)::text)
                    )
                )
            )
      )
  )
ORDER BY
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_text_asc' THEN LOWER(sv.value_text) END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_text_desc' THEN LOWER(sv.value_text) END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_number_asc' THEN sv.value_number END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_number_desc' THEN sv.value_number END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_date_asc' THEN sv.value_date END ASC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'field_date_desc' THEN sv.value_date END DESC NULLS LAST,
    CASE WHEN sqlc.arg(sort_mode)::text = 'oldest' THEN e.created_at END ASC,
    CASE WHEN sqlc.arg(sort_mode)::text = 'oldest' THEN e.id END ASC,
    e.created_at DESC,
    e.id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: ListAllDatabaseEntriesForExport :many
SELECT
    id,
    activity_id,
    author_id,
    status,
    approved_by,
    approved_at,
    created_at,
    updated_at
FROM database_entries
WHERE activity_id = $1
ORDER BY created_at DESC, id DESC;

-- name: GetDatabaseEntryNeighbors :one
WITH ordered AS (
    SELECT
        e.id,
        LAG(e.id) OVER (ORDER BY e.created_at DESC, e.id DESC) AS prev_id,
        LEAD(e.id) OVER (ORDER BY e.created_at DESC, e.id DESC) AS next_id
    FROM database_entries e
    WHERE e.activity_id = sqlc.arg(activity_id)::uuid
      AND (
          sqlc.arg(include_all_pending)::bool
          OR e.status = 'approved'
          OR e.author_id = sqlc.arg(viewer_id)::uuid
      )
)
SELECT
    COALESCE(prev_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS prev_id,
    COALESCE(next_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS next_id
FROM ordered
WHERE id = sqlc.arg(entry_id)::uuid;

-- name: ListDatabaseEntryValuesByEntries :many
SELECT
    id,
    entry_id,
    field_id,
    value_text,
    value_number,
    value_bool,
    value_date,
    value_json,
    file_key,
    file_name,
    file_size,
    file_mime,
    created_at,
    updated_at
FROM database_entry_values
WHERE entry_id = ANY(sqlc.arg(entry_ids)::uuid[])
ORDER BY entry_id ASC, field_id ASC;

-- name: UpsertDatabaseEntryValue :one
INSERT INTO database_entry_values (
    id,
    entry_id,
    field_id,
    value_text,
    value_number,
    value_bool,
    value_date,
    value_json,
    file_key,
    file_name,
    file_size,
    file_mime
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
ON CONFLICT (entry_id, field_id)
DO UPDATE SET
    value_text = EXCLUDED.value_text,
    value_number = EXCLUDED.value_number,
    value_bool = EXCLUDED.value_bool,
    value_date = EXCLUDED.value_date,
    value_json = EXCLUDED.value_json,
    file_key = EXCLUDED.file_key,
    file_name = EXCLUDED.file_name,
    file_size = EXCLUDED.file_size,
    file_mime = EXCLUDED.file_mime,
    updated_at = NOW()
RETURNING
    id,
    entry_id,
    field_id,
    value_text,
    value_number,
    value_bool,
    value_date,
    value_json,
    file_key,
    file_name,
    file_size,
    file_mime,
    created_at,
    updated_at;

-- name: DeleteDatabaseEntryValue :exec
DELETE FROM database_entry_values
WHERE entry_id = $1 AND field_id = $2;

-- name: ListDatabaseEntryStorageKeys :many
SELECT file_key
FROM database_entry_values
WHERE entry_id = $1
  AND file_key IS NOT NULL;

-- name: ListDatabaseStorageKeys :many
SELECT file_key
FROM database_entry_values
WHERE file_key IS NOT NULL;

-- name: ListScopeDatabaseFiles :many
SELECT
    e.activity_id,
    e.author_id,
    v.file_key,
    COALESCE(v.file_size, 0)::bigint AS file_size
FROM database_entry_values v
JOIN database_entries e ON e.id = v.entry_id
WHERE v.file_key IS NOT NULL
  AND (
      e.activity_id = ANY(sqlc.arg(activity_ids)::uuid[])
      OR e.author_id = ANY(sqlc.arg(author_ids)::uuid[])
  );
