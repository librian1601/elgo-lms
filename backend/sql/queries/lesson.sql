-- Queries owned by modules/lesson: lesson_settings, lesson_pages,
-- lesson_branches, lesson_attempts and lesson_attempt_steps. Activities,
-- enrolments and users are asked for through the module's interfaces, never
-- joined here.
--
-- Lock order inside a transaction: the settings (FOR SHARE to record a step, FOR
-- UPDATE to change the lesson or to start an attempt), then the attempt.

-- Settings --------------------------------------------------------------------

-- name: CreateLessonSettings :one
INSERT INTO lesson_settings (activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at)
VALUES (@activity_id, @max_score, @max_attempts, @allow_review, @grading_method, @open_at, @close_at)
RETURNING activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at, metadata, created_at, updated_at;

-- name: GetLessonSettings :one
SELECT activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at, metadata, created_at, updated_at
FROM lesson_settings
WHERE activity_id = @activity_id;

-- name: LockLessonSettings :one
-- Changes to the lesson and the starts of attempts wait for one another and for
-- the steps under way.
SELECT activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at, metadata, created_at, updated_at
FROM lesson_settings
WHERE activity_id = @activity_id
FOR UPDATE;

-- name: ShareLessonSettings :one
-- Steps are recorded side by side, but not while the lesson changes.
SELECT activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at, metadata, created_at, updated_at
FROM lesson_settings
WHERE activity_id = @activity_id
FOR SHARE;

-- name: UpdateLessonSettings :one
UPDATE lesson_settings
SET max_score = @max_score,
    max_attempts = @max_attempts,
    allow_review = @allow_review,
    grading_method = @grading_method,
    open_at = @open_at,
    close_at = @close_at,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, max_score, max_attempts, allow_review, grading_method, open_at, close_at, metadata, created_at, updated_at;

-- Pages -----------------------------------------------------------------------

-- name: ListLessonPages :many
SELECT id, activity_id, position, kind, question_type, title, body_html, metadata, created_at, updated_at
FROM lesson_pages
WHERE activity_id = @activity_id
ORDER BY position, id;

-- name: CountLessonPages :one
SELECT COUNT(*)::int4
FROM lesson_pages
WHERE activity_id = @activity_id;

-- name: CreateLessonPage :one
-- Appends the page. The caller holds the lock of the settings.
INSERT INTO lesson_pages (id, activity_id, position, kind, question_type, title, body_html)
SELECT @id, @activity_id,
       (SELECT COALESCE(MAX(p.position) + 1, 0) FROM lesson_pages AS p WHERE p.activity_id = @activity_id)::int4,
       @kind, sqlc.narg('question_type'), @title, @body_html
RETURNING id, activity_id, position, kind, question_type, title, body_html, metadata, created_at, updated_at;

-- name: UpdateLessonPage :one
UPDATE lesson_pages
SET kind = @kind,
    question_type = @question_type,
    title = @title,
    body_html = @body_html,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, position, kind, question_type, title, body_html, metadata, created_at, updated_at;

-- name: DeleteLessonPage :execrows
DELETE FROM lesson_pages
WHERE id = @id AND activity_id = @activity_id;

-- name: ReorderLessonPages :execrows
UPDATE lesson_pages
SET position = array_position(@page_ids::uuid[], id) - 1, updated_at = NOW()
WHERE activity_id = @activity_id AND id = ANY(@page_ids::uuid[]);

-- name: CountLessonPageSteps :many
SELECT s.page_id, COUNT(*)::int4 AS step_count
FROM lesson_attempt_steps AS s
JOIN lesson_pages AS p ON p.id = s.page_id
WHERE p.activity_id = @activity_id
GROUP BY s.page_id;

-- name: LessonPageHasSteps :one
SELECT EXISTS (SELECT 1 FROM lesson_attempt_steps WHERE page_id = @page_id);

-- name: LessonPageIsTarget :one
-- Whether a branch of another page leads to the page.
SELECT EXISTS (
    SELECT 1 FROM lesson_branches
    WHERE jump_target_page_id = @page_id::uuid AND page_id <> @page_id::uuid
);

-- Branches --------------------------------------------------------------------

-- name: ListLessonBranches :many
SELECT b.id, b.page_id, b.position, b.label, b.answer_text, b.response_html, b.is_correct, b.score,
       b.jump_type, b.jump_target_page_id, b.metadata, b.created_at, b.updated_at
FROM lesson_branches AS b
JOIN lesson_pages AS p ON p.id = b.page_id
WHERE p.activity_id = @activity_id
ORDER BY b.page_id, b.position, b.id;

-- name: UpsertLessonBranch :one
-- A branch that has the id already belongs to the page: the module checks it.
INSERT INTO lesson_branches (
    id, page_id, position, label, answer_text, response_html, is_correct, score, jump_type, jump_target_page_id
)
VALUES (
    @id, @page_id, @position, @label, @answer_text, @response_html, @is_correct, @score, @jump_type, @jump_target_page_id
)
ON CONFLICT (id) DO UPDATE
SET position = EXCLUDED.position,
    label = EXCLUDED.label,
    answer_text = EXCLUDED.answer_text,
    response_html = EXCLUDED.response_html,
    is_correct = EXCLUDED.is_correct,
    score = EXCLUDED.score,
    jump_type = EXCLUDED.jump_type,
    jump_target_page_id = EXCLUDED.jump_target_page_id,
    updated_at = NOW()
WHERE lesson_branches.page_id = EXCLUDED.page_id
RETURNING id, page_id, position, label, answer_text, response_html, is_correct, score,
          jump_type, jump_target_page_id, metadata, created_at, updated_at;

-- name: DeleteOtherLessonBranches :exec
-- Removes the branches of a page that are not among keep_ids.
DELETE FROM lesson_branches
WHERE page_id = @page_id AND id <> ALL(@keep_ids::uuid[]);

-- Attempts --------------------------------------------------------------------

-- name: CreateLessonAttempt :one
INSERT INTO lesson_attempts (id, activity_id, user_id, attempt_number, status, current_page_id, started_at)
VALUES (@id, @activity_id, @user_id, @attempt_number, 'in_progress', @current_page_id, @started_at)
RETURNING id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
          max_points, score, metadata, started_at, completed_at, created_at, updated_at;

-- name: GetLessonAttempt :one
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE id = @id AND activity_id = @activity_id;

-- name: LockLessonAttempt :one
-- The steps of one attempt wait for one another.
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE id = @id AND activity_id = @activity_id
FOR UPDATE;

-- name: ListUserLessonAttempts :many
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE activity_id = @activity_id AND user_id = @user_id
ORDER BY attempt_number;

-- name: ListLessonAttempts :many
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE activity_id = @activity_id
ORDER BY started_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: ListAllLessonAttempts :many
-- Grouped by participant, for the export and to grade everybody again.
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE activity_id = @activity_id
ORDER BY user_id, attempt_number;

-- name: ListLessonAttemptsOfUsers :many
SELECT id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
       max_points, score, metadata, started_at, completed_at, created_at, updated_at
FROM lesson_attempts
WHERE activity_id = @activity_id AND user_id = ANY(@user_ids::uuid[])
ORDER BY user_id, attempt_number;

-- name: LessonAttemptStats :one
SELECT COUNT(DISTINCT user_id)::int4 AS participant_count,
       COUNT(*)::int4 AS attempt_count,
       (COUNT(*) FILTER (WHERE status = 'completed'))::int4 AS completed_count,
       COALESCE(ROUND(AVG(score) FILTER (WHERE status = 'completed'), 2), 0)::numeric AS average_score,
       COALESCE(MAX(score) FILTER (WHERE status = 'completed'), 0)::numeric AS highest_score
FROM lesson_attempts
WHERE activity_id = @activity_id;

-- name: SaveLessonAttempt :one
-- Writes where an attempt stands after a step.
UPDATE lesson_attempts
SET status = @status,
    current_page_id = @current_page_id,
    step_count = @step_count,
    earned_points = @earned_points,
    max_points = @max_points,
    score = @score,
    completed_at = @completed_at,
    updated_at = NOW()
WHERE id = @id
RETURNING id, activity_id, user_id, attempt_number, status, current_page_id, step_count, earned_points,
          max_points, score, metadata, started_at, completed_at, created_at, updated_at;

-- name: MoveLessonAttempts :exec
-- Takes the participants who are on a page to another one, or to none.
UPDATE lesson_attempts
SET current_page_id = sqlc.narg('to_page_id'),
    updated_at = NOW()
WHERE current_page_id = @from_page_id::uuid AND status = 'in_progress';

-- name: RescaleLessonAttempts :exec
-- Puts the scores of completed attempts on a new max_score. Attempts without
-- points have scored all or nothing.
-- CAST(...) rather than ::numeric: sqlc mangles `a / @b::numeric`.
UPDATE lesson_attempts
SET score = CASE
        WHEN max_points > 0
            THEN LEAST(ROUND(earned_points / max_points * CAST(@max_score AS numeric), 2), CAST(@max_score AS numeric))
        WHEN score > 0 THEN CAST(@max_score AS numeric)
        ELSE 0
    END,
    updated_at = NOW()
WHERE activity_id = @activity_id AND status = 'completed';

-- Steps -----------------------------------------------------------------------

-- name: CreateLessonAttemptStep :one
INSERT INTO lesson_attempt_steps (
    id, attempt_id, page_id, branch_id, answer_text, is_correct, points_awarded, points_possible, step_order, answered_at
)
VALUES (
    @id, @attempt_id, @page_id, @branch_id, @answer_text, @is_correct, @points_awarded, @points_possible, @step_order, @answered_at
)
RETURNING id, attempt_id, page_id, branch_id, answer_text, is_correct, points_awarded, points_possible, step_order, metadata, answered_at;

-- name: ListLessonAttemptSteps :many
SELECT id, attempt_id, page_id, branch_id, answer_text, is_correct, points_awarded, points_possible, step_order, metadata, answered_at
FROM lesson_attempt_steps
WHERE attempt_id = @attempt_id
ORDER BY step_order;
