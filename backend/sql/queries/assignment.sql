-- Queries owned by modules/assignment: assignments and assignment_submissions.
-- The parent activities row belongs to modules/activity, which also answers
-- whether an assignment was deleted.
--
-- Lock order inside a transaction: activity row (through modules/activity), then
-- submission slot (advisory), then assignment row, then submission row.

-- Assignments -----------------------------------------------------------------

-- name: CreateAssignment :one
INSERT INTO assignments (
    activity_id, instructions, submission_type, max_score, due_at, allow_late,
    late_cutoff_at, max_file_size_bytes
)
VALUES (
    @activity_id, @instructions, @submission_type, @max_score, @due_at, @allow_late,
    @late_cutoff_at, @max_file_size_bytes
)
RETURNING activity_id, instructions, submission_type, max_score, due_at, allow_late,
          late_cutoff_at, max_file_size_bytes, updated_at;

-- name: GetAssignment :one
SELECT activity_id, instructions, submission_type, max_score, due_at, allow_late,
       late_cutoff_at, max_file_size_bytes, updated_at
FROM assignments
WHERE activity_id = @activity_id;

-- name: LockAssignmentForShare :one
-- Keeps the deadlines and the maximum score still while a submission or a grade
-- is written.
SELECT activity_id, instructions, submission_type, max_score, due_at, allow_late,
       late_cutoff_at, max_file_size_bytes, updated_at
FROM assignments
WHERE activity_id = @activity_id
FOR SHARE;

-- name: LockAssignmentForUpdate :one
SELECT activity_id, instructions, submission_type, max_score, due_at, allow_late,
       late_cutoff_at, max_file_size_bytes, updated_at
FROM assignments
WHERE activity_id = @activity_id
FOR NO KEY UPDATE;

-- name: UpdateAssignment :one
UPDATE assignments
SET instructions = @instructions,
    submission_type = @submission_type,
    max_score = @max_score,
    due_at = @due_at,
    allow_late = @allow_late,
    late_cutoff_at = @late_cutoff_at,
    max_file_size_bytes = @max_file_size_bytes,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, instructions, submission_type, max_score, due_at, allow_late,
          late_cutoff_at, max_file_size_bytes, updated_at;

-- Submissions -----------------------------------------------------------------

-- name: LockSubmissionSlot :exec
-- Serializes the submissions of one user to one assignment, including the first,
-- when there is no row to lock yet.
SELECT pg_advisory_xact_lock(hashtextextended(@lock_name::text, 0));

-- name: GetSubmissionByUser :one
SELECT id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
       submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at
FROM assignment_submissions
WHERE assignment_id = @assignment_id AND user_id = @user_id;

-- name: LockSubmissionByUser :one
SELECT id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
       submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at
FROM assignment_submissions
WHERE assignment_id = @assignment_id AND user_id = @user_id
FOR UPDATE;

-- name: LockSubmission :one
SELECT id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
       submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at
FROM assignment_submissions
WHERE id = @id AND assignment_id = @assignment_id
FOR UPDATE;

-- name: CreateSubmission :one
INSERT INTO assignment_submissions (
    id, assignment_id, user_id, text_content, storage_key, file_name, mime_type, file_size,
    submitted_at, is_late
)
VALUES (
    @id, @assignment_id, @user_id, @text_content, @storage_key, @file_name, @mime_type, @file_size,
    @submitted_at, @is_late
)
RETURNING id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
          submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at;

-- name: ReplaceSubmission :one
-- A graded submission is never overwritten.
UPDATE assignment_submissions
SET text_content = @text_content,
    storage_key = @storage_key,
    file_name = @file_name,
    mime_type = @mime_type,
    file_size = @file_size,
    submitted_at = @submitted_at,
    is_late = @is_late,
    updated_at = NOW()
WHERE id = @id AND status = 'submitted'
RETURNING id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
          submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at;

-- name: GradeSubmission :one
UPDATE assignment_submissions
SET status = 'graded',
    score = @score::float8,
    feedback = @feedback,
    graded_by = @graded_by::uuid,
    graded_at = @graded_at::timestamptz,
    updated_at = NOW()
WHERE id = @id
RETURNING id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
          submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at;

-- name: GetHighestScore :one
-- 0 when nothing has been graded.
SELECT COALESCE(MAX(score), 0)::float8 AS score
FROM assignment_submissions
WHERE assignment_id = @assignment_id;

-- name: ListSubmissions :many
-- Oldest first. An empty status lists every submission. filter_users keeps
-- the submissions of user_ids, the members of a group the course module named.
SELECT id, assignment_id, user_id, status, text_content, storage_key, file_name, mime_type, file_size,
       submitted_at, is_late, score, feedback, graded_by, graded_at, created_at, updated_at
FROM assignment_submissions
WHERE assignment_id = @assignment_id
  AND (@status::text = '' OR status = @status::text)
  AND (NOT @filter_users::bool OR user_id = ANY(@user_ids::uuid[]))
ORDER BY submitted_at, id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountSubmissions :one
SELECT COUNT(*)
FROM assignment_submissions
WHERE assignment_id = @assignment_id
  AND (@status::text = '' OR status = @status::text)
  AND (NOT @filter_users::bool OR user_id = ANY(@user_ids::uuid[]));

-- name: ListReferencedSubmissionStorageKeys :many
SELECT storage_key::text AS storage_key
FROM assignment_submissions
WHERE storage_key IS NOT NULL;

-- Recycle bin -----------------------------------------------------------------

-- name: ListScopeSubmissionFiles :many
-- For modules/trash: the submitted files that go when the assignments, or the
-- accounts of their students, are purged (ON DELETE CASCADE).
SELECT assignment_id, user_id, storage_key::text AS storage_key, file_size::bigint AS size_bytes
FROM assignment_submissions
WHERE storage_key IS NOT NULL
  AND (assignment_id = ANY(@assignment_ids::uuid[]) OR user_id = ANY(@user_ids::uuid[]));

-- name: ListGradedSubmissions :many
-- The grades of an assignment, announced again when it comes back from the
-- recycle bin: deleting it took its column out of the gradebook.
SELECT id, user_id, score::numeric AS score, graded_by, graded_at::timestamptz AS graded_at
FROM assignment_submissions
WHERE assignment_id = @assignment_id AND status = 'graded'
ORDER BY graded_at, id;

-- Calendar --------------------------------------------------------------------

-- name: ListAssignmentsForCalendar :many
SELECT activity_id, instructions, due_at
FROM assignments
WHERE activity_id = ANY(@activity_ids::uuid[])
  AND due_at IS NOT NULL
  AND due_at >= @from_at::timestamptz
  AND due_at <= @to_at::timestamptz
ORDER BY due_at ASC, activity_id ASC;
