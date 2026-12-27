-- Queries owned by modules/h5p (M7-03 Wave 4C): h5p_packages and h5p_results.
-- Activities, enrolments and users are asked for through the module's
-- interfaces, never joined here.
--
-- Lock order inside a transaction: the package (FOR SHARE to record statements,
-- FOR UPDATE to change it), then the result.

-- Packages --------------------------------------------------------------------

-- name: CreateH5pPackage :exec
INSERT INTO h5p_packages (
    activity_id, revision_id, package_filename, package_size, file_count, total_extracted_bytes,
    h5p_title, main_library, main_library_version, libraries_json, h5p_meta_json, storage_prefix,
    files_json, open_at, close_at, uploaded_by
) VALUES (
    @activity_id, @revision_id, @package_filename, @package_size, @file_count, @total_extracted_bytes,
    @h5p_title, @main_library, @main_library_version, @libraries_json, @h5p_meta_json, @storage_prefix,
    @files_json, @open_at, @close_at, @uploaded_by
);

-- name: GetH5pPackage :one
SELECT activity_id, revision_id, package_filename, package_size, file_count, total_extracted_bytes,
       h5p_title, main_library, main_library_version, libraries_json, h5p_meta_json, storage_prefix,
       open_at, close_at, uploaded_by, updated_at
FROM h5p_packages
WHERE activity_id = @activity_id;

-- name: LockH5pPackage :one
-- Changes to the package wait for one another and for the statements being
-- recorded.
SELECT activity_id, revision_id, package_filename, package_size, file_count, total_extracted_bytes,
       h5p_title, main_library, main_library_version, libraries_json, h5p_meta_json, storage_prefix,
       open_at, close_at, uploaded_by, updated_at
FROM h5p_packages
WHERE activity_id = @activity_id
FOR UPDATE;

-- name: ShareH5pWindow :one
-- Statements are recorded side by side, but not while the package changes.
SELECT open_at, close_at
FROM h5p_packages
WHERE activity_id = @activity_id
FOR SHARE;

-- name: UpdateH5pWindow :exec
UPDATE h5p_packages
SET open_at = @open_at,
    close_at = @close_at,
    updated_at = NOW()
WHERE activity_id = @activity_id;

-- name: ReplaceH5pPackage :exec
UPDATE h5p_packages
SET revision_id = @revision_id,
    package_filename = @package_filename,
    package_size = @package_size,
    file_count = @file_count,
    total_extracted_bytes = @total_extracted_bytes,
    h5p_title = @h5p_title,
    main_library = @main_library,
    main_library_version = @main_library_version,
    libraries_json = @libraries_json,
    h5p_meta_json = @h5p_meta_json,
    storage_prefix = @storage_prefix,
    files_json = @files_json,
    uploaded_by = @uploaded_by,
    updated_at = NOW()
WHERE activity_id = @activity_id;

-- name: GetH5pPackageFiles :one
SELECT files_json
FROM h5p_packages
WHERE activity_id = @activity_id;

-- name: GetH5pPackageFile :one
-- One file of a revision, only while that revision is the current one.
SELECT COALESCE(files_json -> @file_path::text, 'null'::jsonb)::jsonb AS file
FROM h5p_packages
WHERE activity_id = @activity_id
  AND revision_id = @revision_id;

-- name: ListH5pPackageFiles :many
-- Files of every package, those of activities in the recycle bin included.
SELECT files_json
FROM h5p_packages;

-- name: ListScopeH5pFiles :many
SELECT activity_id, files_json
FROM h5p_packages
WHERE activity_id = ANY(@activity_ids::uuid[]);

-- Results ---------------------------------------------------------------------

-- name: StartH5pResult :exec
-- Makes sure that there is a row to lock.
INSERT INTO h5p_results (id, activity_id, user_id, first_interacted_at, updated_at)
VALUES (@id, @activity_id, @user_id, @first_interacted_at, @first_interacted_at)
ON CONFLICT (activity_id, user_id) DO NOTHING;

-- name: LockH5pResult :one
SELECT id, activity_id, user_id, status, completed, success, score_raw, score_min, score_max,
       score_scaled, duration_seconds, statement_count, last_verb, sessions_json, metadata,
       first_interacted_at, completed_at, created_at, updated_at
FROM h5p_results
WHERE activity_id = @activity_id AND user_id = @user_id
FOR UPDATE;

-- name: GetH5pResult :one
SELECT id, activity_id, user_id, status, completed, success, score_raw, score_min, score_max,
       score_scaled, duration_seconds, statement_count, last_verb, sessions_json, metadata,
       first_interacted_at, completed_at, created_at, updated_at
FROM h5p_results
WHERE activity_id = @activity_id AND user_id = @user_id;

-- name: SaveH5pResult :exec
UPDATE h5p_results
SET status = @status,
    completed = @completed,
    success = @success,
    score_raw = @score_raw,
    score_min = @score_min,
    score_max = @score_max,
    score_scaled = @score_scaled,
    duration_seconds = @duration_seconds,
    statement_count = @statement_count,
    last_verb = @last_verb,
    sessions_json = @sessions_json,
    completed_at = @completed_at,
    updated_at = @updated_at
WHERE id = @id;

-- name: ListH5pResults :many
SELECT id, activity_id, user_id, status, completed, success, score_raw, score_min, score_max,
       score_scaled, duration_seconds, statement_count, last_verb, sessions_json, metadata,
       first_interacted_at, completed_at, created_at, updated_at
FROM h5p_results
WHERE activity_id = @activity_id
ORDER BY updated_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: ListAllH5pResults :many
SELECT id, activity_id, user_id, status, completed, success, score_raw, score_min, score_max,
       score_scaled, duration_seconds, statement_count, last_verb, sessions_json, metadata,
       first_interacted_at, completed_at, created_at, updated_at
FROM h5p_results
WHERE activity_id = @activity_id
ORDER BY first_interacted_at, id;

-- name: H5pResultStats :one
SELECT COUNT(*)::int4 AS participant_count,
       (COUNT(*) FILTER (WHERE completed))::int4 AS completed_count,
       (COUNT(*) FILTER (WHERE success))::int4 AS passed_count
FROM h5p_results
WHERE activity_id = @activity_id;
