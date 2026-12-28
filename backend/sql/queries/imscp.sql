-- Queries for modules/imscp (M7-03 Wave 4A).

-- name: CreateImscpPackage :one
INSERT INTO imscp_packages (
    activity_id, revision_id, package_filename, package_size, file_count,
    total_extracted_bytes, manifest_title, toc_json, default_entry_path,
    storage_prefix, files_json, uploaded_by
) VALUES (
    @activity_id, @revision_id, @package_filename, @package_size, @file_count,
    @total_extracted_bytes, @manifest_title, @toc_json, @default_entry_path,
    @storage_prefix, @files_json, @uploaded_by
)
RETURNING created_at, updated_at;

-- name: GetImscpPackage :one
SELECT activity_id, revision_id, package_filename, package_size, file_count,
       total_extracted_bytes, manifest_title, toc_json, default_entry_path,
       storage_prefix, uploaded_by, created_at, updated_at
FROM imscp_packages
WHERE activity_id = $1;

-- name: LockImscpPackageFiles :one
-- Serializes replacements of the package, and progress against them.
SELECT files_json
FROM imscp_packages
WHERE activity_id = $1
FOR UPDATE;

-- name: GetImscpPackageFiles :one
SELECT files_json
FROM imscp_packages
WHERE activity_id = $1;

-- name: ShareImscpPackageToc :one
-- Keeps the table of contents from changing until progress on it is saved.
SELECT revision_id, toc_json
FROM imscp_packages
WHERE activity_id = $1
FOR SHARE;

-- name: ReplaceImscpPackage :one
UPDATE imscp_packages
SET revision_id = @revision_id,
    package_filename = @package_filename,
    package_size = @package_size,
    file_count = @file_count,
    total_extracted_bytes = @total_extracted_bytes,
    manifest_title = @manifest_title,
    toc_json = @toc_json,
    default_entry_path = @default_entry_path,
    storage_prefix = @storage_prefix,
    files_json = @files_json,
    uploaded_by = @uploaded_by,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING created_at, updated_at;

-- name: GetImscpPackageFile :one
-- One file of a revision, only while that revision is the current one.
SELECT COALESCE(files_json -> @file_path::text, 'null'::jsonb)::jsonb AS file
FROM imscp_packages
WHERE activity_id = @activity_id
  AND revision_id = @revision_id;

-- name: GetImscpProgress :one
SELECT last_item_id, visited_item_ids, updated_at
FROM imscp_progress
WHERE activity_id = $1
  AND user_id = $2;

-- name: RecordImscpVisit :one
INSERT INTO imscp_progress (activity_id, user_id, last_item_id, visited_item_ids)
VALUES (@activity_id, @user_id, @item_id::text, jsonb_build_array(@item_id::text))
ON CONFLICT (activity_id, user_id) DO UPDATE
SET last_item_id = EXCLUDED.last_item_id,
    visited_item_ids = CASE
        WHEN imscp_progress.visited_item_ids @> EXCLUDED.visited_item_ids
            THEN imscp_progress.visited_item_ids
        ELSE imscp_progress.visited_item_ids || EXCLUDED.visited_item_ids
    END,
    updated_at = NOW()
RETURNING last_item_id, visited_item_ids, updated_at;

-- name: PruneImscpProgress :exec
-- After a replacement: forgets the pages that the new package does not have.
UPDATE imscp_progress p
SET visited_item_ids = COALESCE((
        SELECT jsonb_agg(visited.id ORDER BY visited.position)
        FROM jsonb_array_elements_text(p.visited_item_ids) WITH ORDINALITY AS visited(id, position)
        WHERE visited.id = ANY(@item_ids::text[])
    ), '[]'::jsonb),
    last_item_id = CASE WHEN p.last_item_id = ANY(@item_ids::text[]) THEN p.last_item_id END
WHERE p.activity_id = @activity_id;

-- name: ListImscpPackageFiles :many
-- Files of every package, those of activities in the recycle bin included.
SELECT files_json
FROM imscp_packages;

-- name: ListScopeImscpFiles :many
SELECT activity_id, files_json
FROM imscp_packages
WHERE activity_id = ANY(@activity_ids::uuid[]);
