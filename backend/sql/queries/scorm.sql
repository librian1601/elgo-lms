-- Queries owned by modules/scorm (M7-03 Wave 4B): scorm_packages, scorm_attempts
-- and scorm_cmi_entries. Activities, enrolments and users are asked for through
-- the module's interfaces, never joined here.
--
-- Lock order inside a transaction: the package (FOR SHARE to track, FOR UPDATE
-- to change it or to start an attempt), then the attempt.

-- Packages --------------------------------------------------------------------

-- name: CreateScormPackage :one
INSERT INTO scorm_packages (
    activity_id, revision_id, scorm_version, package_filename, package_size, file_count,
    total_extracted_bytes, manifest_title, scos_json, default_sco_id, storage_prefix, files_json,
    max_score, max_attempts, grading_method, passing_score, open_at, close_at, uploaded_by
) VALUES (
    @activity_id, @revision_id, @scorm_version, @package_filename, @package_size, @file_count,
    @total_extracted_bytes, @manifest_title, @scos_json, @default_sco_id, @storage_prefix, @files_json,
    @max_score, @max_attempts, @grading_method, @passing_score, @open_at, @close_at, @uploaded_by
)
RETURNING updated_at;

-- name: GetScormPackage :one
SELECT activity_id, revision_id, scorm_version, package_filename, package_size, file_count,
       total_extracted_bytes, manifest_title, scos_json, default_sco_id, storage_prefix,
       max_score, max_attempts, grading_method, passing_score, open_at, close_at, uploaded_by, updated_at
FROM scorm_packages
WHERE activity_id = @activity_id;

-- name: LockScormPackage :one
-- Changes to the package and the starts of attempts wait for one another and
-- for the tracking under way.
SELECT activity_id, revision_id, scorm_version, package_filename, package_size, file_count,
       total_extracted_bytes, manifest_title, scos_json, default_sco_id, storage_prefix,
       max_score, max_attempts, grading_method, passing_score, open_at, close_at, uploaded_by, updated_at
FROM scorm_packages
WHERE activity_id = @activity_id
FOR UPDATE;

-- name: ShareScormPackage :one
-- Attempts are tracked side by side, but not while the package changes.
SELECT activity_id, revision_id, scorm_version, package_filename, package_size, file_count,
       total_extracted_bytes, manifest_title, scos_json, default_sco_id, storage_prefix,
       max_score, max_attempts, grading_method, passing_score, open_at, close_at, uploaded_by, updated_at
FROM scorm_packages
WHERE activity_id = @activity_id
FOR SHARE;

-- name: UpdateScormSettings :exec
UPDATE scorm_packages
SET max_score = @max_score,
    max_attempts = @max_attempts,
    grading_method = @grading_method,
    passing_score = @passing_score,
    open_at = @open_at,
    close_at = @close_at,
    updated_at = NOW()
WHERE activity_id = @activity_id;

-- name: ReplaceScormPackage :one
UPDATE scorm_packages
SET revision_id = @revision_id,
    scorm_version = @scorm_version,
    package_filename = @package_filename,
    package_size = @package_size,
    file_count = @file_count,
    total_extracted_bytes = @total_extracted_bytes,
    manifest_title = @manifest_title,
    scos_json = @scos_json,
    default_sco_id = @default_sco_id,
    storage_prefix = @storage_prefix,
    files_json = @files_json,
    uploaded_by = @uploaded_by,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING updated_at;

-- name: GetScormPackageFiles :one
SELECT files_json
FROM scorm_packages
WHERE activity_id = @activity_id;

-- name: GetScormPackageFile :one
-- One file of a revision, only while that revision is the current one.
SELECT COALESCE(files_json -> @file_path::text, 'null'::jsonb)::jsonb AS file
FROM scorm_packages
WHERE activity_id = @activity_id
  AND revision_id = @revision_id;

-- name: ListScormPackageFiles :many
-- Files of every package, those of activities in the recycle bin included.
SELECT files_json
FROM scorm_packages;

-- name: ListScopeScormFiles :many
SELECT activity_id, files_json
FROM scorm_packages
WHERE activity_id = ANY(@activity_ids::uuid[]);

-- Attempts --------------------------------------------------------------------

-- name: CreateScormAttempt :one
INSERT INTO scorm_attempts (id, activity_id, user_id, attempt_number, started_at, last_accessed_at)
VALUES (@id, @activity_id, @user_id, @attempt_number, @started_at, @started_at)
RETURNING id, activity_id, user_id, attempt_number, status, completion_status, success_status,
          score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
          metadata, started_at, last_accessed_at, completed_at, created_at, updated_at;

-- name: LockScormAttempt :one
SELECT id, activity_id, user_id, attempt_number, status, completion_status, success_status,
       score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
       metadata, started_at, last_accessed_at, completed_at, created_at, updated_at
FROM scorm_attempts
WHERE id = @id AND activity_id = @activity_id
FOR UPDATE;

-- name: SaveScormAttempt :one
UPDATE scorm_attempts
SET status = @status,
    completion_status = @completion_status,
    success_status = @success_status,
    score_raw = @score_raw,
    score_min = @score_min,
    score_max = @score_max,
    score_scaled = @score_scaled,
    normalized_score = @normalized_score,
    total_time_seconds = @total_time_seconds,
    last_accessed_at = @last_accessed_at,
    completed_at = @completed_at,
    updated_at = NOW()
WHERE id = @id
RETURNING id, activity_id, user_id, attempt_number, status, completion_status, success_status,
          score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
          metadata, started_at, last_accessed_at, completed_at, created_at, updated_at;

-- name: RescaleScormAttempts :exec
-- Puts the scores on a new max_score.
-- CAST(...) rather than ::numeric: sqlc mangles `a / @b::numeric`.
UPDATE scorm_attempts
SET normalized_score = LEAST(
        ROUND(normalized_score * CAST(@max_score AS numeric) / CAST(@previous_max_score AS numeric), 4),
        CAST(@max_score AS numeric)
    ),
    updated_at = NOW()
WHERE activity_id = @activity_id AND normalized_score IS NOT NULL;

-- name: ListUserScormAttempts :many
SELECT id, activity_id, user_id, attempt_number, status, completion_status, success_status,
       score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
       metadata, started_at, last_accessed_at, completed_at, created_at, updated_at
FROM scorm_attempts
WHERE activity_id = @activity_id AND user_id = @user_id
ORDER BY attempt_number;

-- name: ListScormAttempts :many
SELECT id, activity_id, user_id, attempt_number, status, completion_status, success_status,
       score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
       metadata, started_at, last_accessed_at, completed_at, created_at, updated_at
FROM scorm_attempts
WHERE activity_id = @activity_id
ORDER BY last_accessed_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: ListAllScormAttempts :many
-- Grouped by participant, for the export and to grade everybody again.
SELECT id, activity_id, user_id, attempt_number, status, completion_status, success_status,
       score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
       metadata, started_at, last_accessed_at, completed_at, created_at, updated_at
FROM scorm_attempts
WHERE activity_id = @activity_id
ORDER BY user_id, attempt_number;

-- name: ListScormAttemptsOfUsers :many
SELECT id, activity_id, user_id, attempt_number, status, completion_status, success_status,
       score_raw, score_min, score_max, score_scaled, normalized_score, total_time_seconds,
       metadata, started_at, last_accessed_at, completed_at, created_at, updated_at
FROM scorm_attempts
WHERE activity_id = @activity_id AND user_id = ANY(@user_ids::uuid[])
ORDER BY user_id, attempt_number;

-- name: ScormAttemptStats :one
SELECT COUNT(DISTINCT user_id)::int4 AS participant_count,
       COUNT(*)::int4 AS attempt_count,
       (COUNT(*) FILTER (WHERE completion_status = 'completed' OR success_status = 'passed'))::int4 AS completed_count
FROM scorm_attempts
WHERE activity_id = @activity_id;

-- Data model ------------------------------------------------------------------

-- name: UpsertScormEntries :exec
INSERT INTO scorm_cmi_entries (attempt_id, sco_id, cmi_key, cmi_value)
SELECT @attempt_id::uuid, @sco_id::text, unnest(@keys::text[]), unnest(@vals::text[])
ON CONFLICT (attempt_id, sco_id, cmi_key) DO UPDATE
SET cmi_value = EXCLUDED.cmi_value,
    updated_at = NOW();

-- name: CountScormEntries :one
SELECT COUNT(*)::int4
FROM scorm_cmi_entries
WHERE attempt_id = @attempt_id AND sco_id = @sco_id;

-- name: ListScormEntries :many
SELECT cmi_key, cmi_value
FROM scorm_cmi_entries
WHERE attempt_id = @attempt_id AND sco_id = @sco_id;

-- name: ListScormEntriesByKey :many
-- The elements that a summary of the attempt is made of, for all of its SCOs.
SELECT sco_id, cmi_key, cmi_value
FROM scorm_cmi_entries
WHERE attempt_id = @attempt_id AND cmi_key = ANY(@keys::text[]);

-- name: DeleteScormEntry :exec
DELETE FROM scorm_cmi_entries
WHERE attempt_id = @attempt_id AND sco_id = @sco_id AND cmi_key = @cmi_key;

-- name: PruneScormEntries :exec
-- After a replacement: forgets what attempts under way hold for SCOs that the
-- new package does not have.
DELETE FROM scorm_cmi_entries e
USING scorm_attempts a
WHERE a.id = e.attempt_id
  AND a.activity_id = @activity_id
  AND a.status = 'in_progress'
  AND NOT (e.sco_id = ANY(@sco_ids::text[]));
