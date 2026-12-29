-- Queries owned by modules/completion: activity_completion_rules,
-- activity_prerequisites, and activity_completions.
-- Strictly isolated: never joins courses, users, enrollments, or activities.

-- name: LockCourseCompletionGraph :exec
-- Serializes prerequisite graph edits within one course so cycle detection sees
-- a consistent set of directed edges.
SELECT pg_advisory_xact_lock(hashtextextended('completion.prereq_graph:' || @course_id::text, 0));

-- name: UpsertActivityCompletionRule :one
INSERT INTO activity_completion_rules (
    activity_id, mode, require_view, require_submit, require_grade, min_grade_percent, metadata
)
VALUES (
    @activity_id, @mode, @require_view, @require_submit, @require_grade, @min_grade_percent, @metadata
)
ON CONFLICT (activity_id) DO UPDATE
SET mode = EXCLUDED.mode,
    require_view = EXCLUDED.require_view,
    require_submit = EXCLUDED.require_submit,
    require_grade = EXCLUDED.require_grade,
    min_grade_percent = EXCLUDED.min_grade_percent,
    metadata = EXCLUDED.metadata,
    updated_at = NOW()
RETURNING activity_id, mode, require_view, require_submit, require_grade, min_grade_percent,
          metadata, created_at, updated_at;

-- name: GetActivityCompletionRule :one
SELECT activity_id, mode, require_view, require_submit, require_grade, min_grade_percent,
       metadata, created_at, updated_at
FROM activity_completion_rules
WHERE activity_id = @activity_id;

-- name: ListCompletionRulesByActivities :many
SELECT activity_id, mode, require_view, require_submit, require_grade, min_grade_percent,
       metadata, created_at, updated_at
FROM activity_completion_rules
WHERE activity_id = ANY(@activity_ids::uuid[]);

-- name: ListPrerequisitesByActivities :many
SELECT activity_id, prerequisite_activity_id, created_at
FROM activity_prerequisites
WHERE activity_id = ANY(@activity_ids::uuid[])
ORDER BY activity_id, created_at, prerequisite_activity_id;

-- name: ListActivityPrerequisites :many
SELECT prerequisite_activity_id
FROM activity_prerequisites
WHERE activity_id = @activity_id
ORDER BY created_at, prerequisite_activity_id;

-- name: DeleteActivityPrerequisites :exec
DELETE FROM activity_prerequisites
WHERE activity_id = @activity_id;

-- name: InsertActivityPrerequisite :exec
INSERT INTO activity_prerequisites (activity_id, prerequisite_activity_id)
VALUES (@activity_id, @prerequisite_activity_id)
ON CONFLICT DO NOTHING;

-- name: GetActivityCompletion :one
SELECT activity_id, user_id, status, source, completed_at, metadata, updated_at
FROM activity_completions
WHERE activity_id = @activity_id AND user_id = @user_id;

-- name: LockActivityCompletionSlot :exec
-- Serializes the writers of one user's completion of one activity, also while the
-- row does not exist yet and LockActivityCompletion has nothing to lock.
SELECT pg_advisory_xact_lock(hashtextextended('completion.state:' || @activity_id::text || ':' || @user_id::text, 0));

-- name: LockActivityCompletion :one
SELECT activity_id, user_id, status, source, completed_at, metadata, updated_at
FROM activity_completions
WHERE activity_id = @activity_id AND user_id = @user_id
FOR UPDATE;

-- name: UpsertActivityCompletion :one
INSERT INTO activity_completions (
    activity_id, user_id, status, source, completed_at, metadata, updated_at
)
VALUES (
    @activity_id, @user_id, @status, @source, @completed_at, @metadata, NOW()
)
ON CONFLICT (activity_id, user_id) DO UPDATE
SET status = EXCLUDED.status,
    source = EXCLUDED.source,
    completed_at = EXCLUDED.completed_at,
    metadata = EXCLUDED.metadata,
    updated_at = NOW()
RETURNING activity_id, user_id, status, source, completed_at, metadata, updated_at;

-- name: ListUserCompletionsByActivities :many
SELECT activity_id, user_id, status, source, completed_at, metadata, updated_at
FROM activity_completions
WHERE user_id = @user_id
  AND activity_id = ANY(@activity_ids::uuid[]);

-- name: ListCompletionsByActivitiesAndUsers :many
SELECT activity_id, user_id, status, source, completed_at, metadata, updated_at
FROM activity_completions
WHERE activity_id = ANY(@activity_ids::uuid[])
  AND user_id = ANY(@user_ids::uuid[]);
