-- Queries owned by modules/quiz: questions, quizzes, quiz_questions,
-- quiz_attempts and quiz_responses. The parent activities row belongs to
-- modules/activity, which also answers whether a quiz was deleted.
--
-- Lock order inside a transaction: activity row (through modules/activity),
-- then attempt slot (advisory), then quiz row, then attempt row, then question
-- rows, then response rows.
--
-- question_id in quiz_questions and quiz_responses is checked at COMMIT
-- (DEFERRABLE INITIALLY DEFERRED), so a missing question surfaces there.

-- Questions -------------------------------------------------------------------

-- name: CreateQuestion :one
INSERT INTO questions (id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by)
VALUES (@id, @course_id, @category_id, @kind, @prompt, @payload, @default_points, @tags::text[], @created_by)
RETURNING id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at;

-- name: GetQuestion :one
SELECT id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at
FROM questions
WHERE id = @id AND deleted_at IS NULL;

-- name: LockQuestion :one
-- Blocks quiz edits that would add the question until the caller commits.
SELECT id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at
FROM questions
WHERE id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: UpdateQuestion :one
UPDATE questions
SET category_id = @category_id,
    prompt = @prompt,
    payload = @payload,
    default_points = @default_points,
    tags = @tags::text[],
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at;

-- name: SoftDeleteQuestion :execrows
UPDATE questions
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- name: ListQuestions :many
-- Newest first. Empty filters match everything. The tag filter uses @> so that
-- idx_questions_tags_active can serve it; search is a substring of the prompt,
-- with LIKE wildcards escaped by the caller.
SELECT id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at
FROM questions
WHERE course_id = @course_id
  AND deleted_at IS NULL
  AND (@kind::text = '' OR kind = @kind::text)
  AND (@tag::text = '' OR tags @> ARRAY[@tag::text])
  AND (@search::text = '' OR prompt ILIKE '%' || @search::text || '%')
  AND (COALESCE(cardinality(@category_ids::uuid[]), 0) = 0 OR category_id = ANY(@category_ids::uuid[]))
ORDER BY created_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountQuestions :one
SELECT COUNT(*)
FROM questions
WHERE course_id = @course_id
  AND deleted_at IS NULL
  AND (@kind::text = '' OR kind = @kind::text)
  AND (@tag::text = '' OR tags @> ARRAY[@tag::text])
  AND (@search::text = '' OR prompt ILIKE '%' || @search::text || '%')
  AND (COALESCE(cardinality(@category_ids::uuid[]), 0) = 0 OR category_id = ANY(@category_ids::uuid[]));

-- name: ListQuizzesUsingQuestion :many
-- Served by idx_quiz_questions_question.
SELECT DISTINCT quiz_id
FROM quiz_questions
WHERE question_id = @question_id;

-- name: LockCourseQuestionsForShare :many
-- The live questions of a course among ids. FOR SHARE keeps them from being
-- deleted, or soft-deleted, until the quiz that lists them is committed.
SELECT id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at
FROM questions
WHERE id = ANY(@ids::uuid[]) AND course_id = @course_id AND deleted_at IS NULL
ORDER BY id
FOR SHARE;

-- name: GetQuestionsByIDs :many
-- Includes deleted questions: attempts keep the questions they were given.
SELECT id, course_id, category_id, kind, prompt, payload, default_points, tags, created_by, created_at, updated_at
FROM questions
WHERE id = ANY(@ids::uuid[]);

-- name: BulkMoveQuestions :execrows
UPDATE questions
SET category_id = @target_category_id, updated_at = NOW()
WHERE course_id = @course_id
  AND id = ANY(@question_ids::uuid[])
  AND deleted_at IS NULL;

-- Question Categories ---------------------------------------------------------

-- name: LockQuestionCategoryTree :exec
-- Serializes structural changes (create, reparent, delete) within one course's
-- question category tree so cycle and depth checks see a stable tree.
SELECT pg_advisory_xact_lock(hashtextextended('quiz.question_category_tree:' || @course_id::text, 0));

-- name: EnsureDefaultQuestionCategory :exec
INSERT INTO question_categories (
    id, course_id, parent_id, name, description, position, is_default, created_by
)
VALUES (@id, @course_id, NULL, @name, '', 0, TRUE, @created_by)
ON CONFLICT (course_id) WHERE is_default = TRUE AND deleted_at IS NULL
DO NOTHING;

-- name: GetDefaultQuestionCategory :one
SELECT id, course_id, parent_id, name, description, position, is_default,
       created_by, created_at, updated_at
FROM question_categories
WHERE course_id = @course_id AND is_default = TRUE AND deleted_at IS NULL;

-- name: CreateQuestionCategory :one
INSERT INTO question_categories (
    id, course_id, parent_id, name, description, position, is_default, created_by
)
VALUES (@id, @course_id, @parent_id, @name, @description, @position, FALSE, @created_by)
RETURNING id, course_id, parent_id, name, description, position, is_default,
          created_by, created_at, updated_at;

-- name: ListQuestionCategoriesWithCounts :many
SELECT
    qc.id,
    qc.course_id,
    qc.parent_id,
    qc.name,
    qc.description,
    qc.position,
    qc.is_default,
    qc.created_by,
    qc.created_at,
    qc.updated_at,
    COUNT(q.id)::BIGINT AS question_count
FROM question_categories AS qc
LEFT JOIN questions AS q
    ON q.category_id = qc.id
   AND q.course_id = qc.course_id
   AND q.deleted_at IS NULL
WHERE qc.course_id = @course_id AND qc.deleted_at IS NULL
GROUP BY qc.id
ORDER BY qc.is_default DESC, qc.position ASC, LOWER(qc.name) ASC, qc.id ASC;

-- name: GetQuestionCategory :one
SELECT id, course_id, parent_id, name, description, position, is_default,
       created_by, created_at, updated_at
FROM question_categories
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL;

-- name: LockQuestionCategoryForUpdate :one
SELECT id, course_id, parent_id, name, description, position, is_default,
       created_by, created_at, updated_at
FROM question_categories
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL
FOR UPDATE;

-- name: UpdateQuestionCategory :one
UPDATE question_categories
SET parent_id = @parent_id,
    name = @name,
    description = @description,
    position = @position,
    updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL
RETURNING id, course_id, parent_id, name, description, position, is_default,
          created_by, created_at, updated_at;

-- name: ListQuestionCategoryAncestorIDs :many
-- Walks from start up to the root in the same course (including start); depth < 16 bounds cycles.
WITH RECURSIVE ancestors AS (
    SELECT start.id, start.parent_id, 1 AS depth
    FROM question_categories start
    WHERE start.id = @start_id AND start.course_id = @course_id AND start.deleted_at IS NULL
    UNION ALL
    SELECT parent.id, parent.parent_id, ancestors.depth + 1
    FROM question_categories parent
    JOIN ancestors ON parent.id = ancestors.parent_id
    WHERE parent.course_id = @course_id AND parent.deleted_at IS NULL AND ancestors.depth < 16
)
SELECT ancestors.id FROM ancestors ORDER BY ancestors.depth ASC;

-- name: GetQuestionCategorySubtreeHeight :one
WITH RECURSIVE subtree AS (
    SELECT start.id, 0 AS depth
    FROM question_categories start
    WHERE start.id = @root_id AND start.course_id = @course_id AND start.deleted_at IS NULL
    UNION ALL
    SELECT child.id, subtree.depth + 1
    FROM question_categories child
    JOIN subtree ON child.parent_id = subtree.id
    WHERE child.course_id = @course_id AND child.deleted_at IS NULL AND subtree.depth < 16
)
SELECT COALESCE(MAX(subtree.depth), 0)::int AS height FROM subtree;

-- name: ListQuestionCategorySubtreeIDs :many
WITH RECURSIVE subtree AS (
    SELECT start.id, 0 AS depth
    FROM question_categories start
    WHERE start.id = @root_id AND start.course_id = @course_id AND start.deleted_at IS NULL
    UNION ALL
    SELECT child.id, subtree.depth + 1
    FROM question_categories child
    JOIN subtree ON child.parent_id = subtree.id
    WHERE child.course_id = @course_id AND child.deleted_at IS NULL AND subtree.depth < 16
)
SELECT subtree.id FROM subtree;

-- name: CountQuestionCategoryQuestions :one
SELECT COUNT(*)::BIGINT
FROM questions
WHERE course_id = @course_id AND category_id = @category_id AND deleted_at IS NULL;

-- name: CountQuestionCategorySubcategories :one
SELECT COUNT(*)::BIGINT
FROM question_categories
WHERE course_id = @course_id AND parent_id = @category_id AND deleted_at IS NULL;

-- name: ReassignQuestionCategoryQuestions :execrows
UPDATE questions
SET category_id = @target_category_id, updated_at = NOW()
WHERE course_id = @course_id AND category_id = @source_category_id AND deleted_at IS NULL;

-- name: ReparentQuestionCategoryChildren :execrows
UPDATE question_categories
SET parent_id = @target_parent_id, updated_at = NOW()
WHERE course_id = @course_id AND parent_id = @source_parent_id AND deleted_at IS NULL;

-- name: SoftDeleteQuestionCategory :execrows
UPDATE question_categories
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL;

-- Quizzes ---------------------------------------------------------------------

-- name: CreateQuiz :one
INSERT INTO quizzes (
    activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
    shuffle_questions, shuffle_options, show_results_mode, max_score
)
VALUES (
    @activity_id, @instructions, @time_limit_seconds, @open_at, @close_at, @max_attempts,
    @shuffle_questions, @shuffle_options, @show_results_mode, @max_score
)
RETURNING activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
          shuffle_questions, shuffle_options, show_results_mode, max_score, updated_at;

-- name: GetQuiz :one
SELECT activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
       shuffle_questions, shuffle_options, show_results_mode, max_score, updated_at
FROM quizzes
WHERE activity_id = @activity_id;

-- name: LockQuizForShare :one
-- Keeps the settings and the question list still while an attempt starts.
SELECT activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
       shuffle_questions, shuffle_options, show_results_mode, max_score, updated_at
FROM quizzes
WHERE activity_id = @activity_id
FOR SHARE;

-- name: LockQuizForUpdate :one
SELECT activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
       shuffle_questions, shuffle_options, show_results_mode, max_score, updated_at
FROM quizzes
WHERE activity_id = @activity_id
FOR NO KEY UPDATE;

-- name: UpdateQuiz :one
UPDATE quizzes
SET instructions = @instructions,
    time_limit_seconds = @time_limit_seconds,
    open_at = @open_at,
    close_at = @close_at,
    max_attempts = @max_attempts,
    shuffle_questions = @shuffle_questions,
    shuffle_options = @shuffle_options,
    show_results_mode = @show_results_mode,
    max_score = @max_score,
    updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, instructions, time_limit_seconds, open_at, close_at, max_attempts,
          shuffle_questions, shuffle_options, show_results_mode, max_score, updated_at;

-- name: ListQuizQuestions :many
SELECT id, quiz_id, question_id, position, points
FROM quiz_questions
WHERE quiz_id = @quiz_id
ORDER BY position, id;

-- name: DeleteQuizQuestions :exec
DELETE FROM quiz_questions
WHERE quiz_id = @quiz_id;

-- name: InsertQuizQuestions :exec
-- One statement for the whole list. The arrays have equal lengths, and set
-- returning functions in one select list advance in lockstep.
INSERT INTO quiz_questions (id, quiz_id, question_id, position, points)
SELECT unnest(@ids::uuid[]), @quiz_id::uuid, unnest(@question_ids::uuid[]),
       unnest(@positions::int4[]), unnest(@points::float8[]);

-- name: QuizHasAttempts :one
-- Served by idx_quiz_attempts_quiz_status.
SELECT EXISTS (SELECT 1 FROM quiz_attempts WHERE quiz_id = @quiz_id);

-- name: QuizzesHaveAttempts :one
-- Whether any of the quizzes, deleted ones included, has an attempt. Asked
-- before their section is deleted, which would delete the attempts with it.
-- Served by idx_quiz_attempts_quiz_status.
SELECT EXISTS (SELECT 1 FROM quiz_attempts WHERE quiz_id = ANY(@quiz_ids::uuid[]));

-- Attempts --------------------------------------------------------------------

-- name: LockAttemptSlot :exec
-- Serializes the starts of one user in one quiz, including the first, when
-- there is no row to lock yet.
SELECT pg_advisory_xact_lock(hashtextextended(@lock_name::text, 0));

-- name: GetOpenAttempt :one
-- Served by uq_quiz_attempts_active_user.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE quiz_id = @quiz_id AND user_id = @user_id AND status = 'in_progress';

-- name: LastAttemptNumber :one
-- 0 before the first attempt.
SELECT COALESCE(MAX(attempt_number), 0)::int4 AS attempt_number
FROM quiz_attempts
WHERE quiz_id = @quiz_id AND user_id = @user_id;

-- name: CreateAttempt :one
INSERT INTO quiz_attempts (
    id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, question_order, max_score
)
VALUES (
    @id, @quiz_id, @user_id, @attempt_number, 'in_progress', @started_at, @deadline_at,
    @question_order, @max_score
)
RETURNING id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
          question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason;

-- name: GetAttempt :one
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE id = @id;

-- name: LockAttemptForShare :one
-- Taken by autosave: answers are written in parallel, but never once the
-- attempt is being closed, which takes the row lock below.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE id = @id
FOR SHARE;

-- name: LockAttemptForUpdate :one
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE id = @id
FOR NO KEY UPDATE;

-- name: ClaimExpiredAttempt :one
-- The open attempt whose deadline passed longest ago, skipping those another
-- worker or request holds and those in exclude_ids, which the sweeper failed to
-- close a moment ago. The predicate matches the partial index
-- idx_quiz_attempts_deadline_in_progress.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE status = 'in_progress' AND deadline_at IS NOT NULL AND deadline_at < @cutoff
  AND id <> ALL(COALESCE(@exclude_ids::uuid[], '{}'::uuid[]))
ORDER BY deadline_at
LIMIT 1
FOR NO KEY UPDATE SKIP LOCKED;

-- name: ListOpenAttemptIDs :many
-- An empty ids lists every open attempt of the quiz.
SELECT id
FROM quiz_attempts
WHERE quiz_id = @quiz_id
  AND status = 'in_progress'
  AND (cardinality(@ids::uuid[]) = 0 OR id = ANY(@ids::uuid[]))
ORDER BY id;

-- name: ListUserAttempts :many
-- Served by idx_quiz_attempts_user_quiz.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE quiz_id = @quiz_id AND user_id = @user_id
ORDER BY attempt_number;

-- name: ListQuizAttempts :many
-- Oldest first. An empty status lists every attempt.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE quiz_id = @quiz_id
  AND (@status::text = '' OR status = @status::text)
ORDER BY started_at, id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountQuizAttempts :one
SELECT COUNT(*)
FROM quiz_attempts
WHERE quiz_id = @quiz_id
  AND (@status::text = '' OR status = @status::text);

-- name: GetAttemptTimers :many
-- What the exam timer of each attempt says, for the WebSocket heartbeat.
SELECT id, status, deadline_at, submitted_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE id = ANY(@ids::uuid[]);

-- name: CloseAttempt :one
-- Ends an open attempt. score and graded_at stay NULL until every answer is
-- graded.
UPDATE quiz_attempts
SET status = @status,
    submitted_at = @submitted_at,
    score = @score,
    graded_at = @graded_at,
    metadata = metadata || jsonb_build_object('submit_reason', @submit_reason::text),
    updated_at = NOW()
WHERE id = @id AND status = 'in_progress'
RETURNING id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
          question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason;

-- name: GradeAttempt :one
UPDATE quiz_attempts
SET status = 'graded',
    score = @score::float8,
    graded_at = @graded_at::timestamptz,
    updated_at = NOW()
WHERE id = @id AND status IN ('grading', 'graded')
RETURNING id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
          question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason;

-- Responses -------------------------------------------------------------------

-- name: SaveResponse :one
-- Idempotent autosave: a replayed or late answer, with a seq that is not
-- higher than the stored one, changes nothing and returns no row.
INSERT INTO quiz_responses (id, attempt_id, question_id, seq, answer_payload)
VALUES (@id, @attempt_id, @question_id, @seq, @answer_payload)
ON CONFLICT (attempt_id, question_id) DO UPDATE
SET seq = EXCLUDED.seq,
    answer_payload = EXCLUDED.answer_payload,
    answered_at = NOW(),
    updated_at = NOW()
WHERE EXCLUDED.seq > quiz_responses.seq
RETURNING question_id, seq, answered_at;

-- name: GetResponseVersion :one
SELECT question_id, seq, answered_at
FROM quiz_responses
WHERE attempt_id = @attempt_id AND question_id = @question_id;

-- name: ListResponses :many
-- Served by uq_quiz_responses_attempt_question.
SELECT id, attempt_id, question_id, seq, answer_payload, is_correct, points_awarded, feedback,
       graded_by, graded_at, answered_at, updated_at
FROM quiz_responses
WHERE attempt_id = @attempt_id;

-- name: InsertBlankResponses :exec
-- Gives every unanswered question of a closed attempt a row to grade.
INSERT INTO quiz_responses (id, attempt_id, question_id, seq, answer_payload)
SELECT unnest(@ids::uuid[]), @attempt_id::uuid, unnest(@question_ids::uuid[]), 0, '{}'::jsonb
ON CONFLICT (attempt_id, question_id) DO NOTHING;

-- name: AutoGradeResponses :exec
-- Writes what the grader decided, for many answers of one attempt at once. A
-- NULL in is_correct (an unanswered essay) is passed as the text 'null'.
UPDATE quiz_responses AS r
SET is_correct = NULLIF(t.is_correct, 'null')::boolean,
    points_awarded = t.points,
    graded_by = NULL,
    graded_at = @graded_at::timestamptz,
    updated_at = NOW()
FROM (
    SELECT unnest(@question_ids::uuid[]) AS question_id,
           unnest(@is_correct::text[]) AS is_correct,
           unnest(@points::float8[]) AS points
) AS t
WHERE r.attempt_id = @attempt_id AND r.question_id = t.question_id;

-- name: GradeResponse :one
UPDATE quiz_responses
SET points_awarded = @points_awarded::float8,
    feedback = @feedback,
    graded_by = @graded_by::uuid,
    graded_at = @graded_at::timestamptz,
    updated_at = NOW()
WHERE attempt_id = @attempt_id AND question_id = @question_id
RETURNING id, attempt_id, question_id, seq, answer_payload, is_correct, points_awarded, feedback,
          graded_by, graded_at, answered_at, updated_at;

-- Proctoring ------------------------------------------------------------------

-- name: ListAllQuizAttempts :many
-- Lists every attempt of a quiz for the live proctoring snapshot, active first.
SELECT id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
       question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason
FROM quiz_attempts
WHERE quiz_id = @quiz_id
ORDER BY (status = 'in_progress') DESC, started_at DESC, id DESC;

-- name: ListAttemptResponseStats :many
-- Batch progress summary per attempt for proctoring (zero N+1, never leaks answer content).
SELECT attempt_id,
       COUNT(*) FILTER (
           WHERE answer_payload <> '{}'::jsonb
             AND NOT (answer_payload ? 'text' AND btrim(answer_payload->>'text') = '')
             AND NOT (answer_payload ? 'option_ids' AND jsonb_array_length(answer_payload->'option_ids') = 0)
       )::int AS answered_count,
       MAX(answered_at)::timestamptz AS last_saved_at
FROM quiz_responses
WHERE attempt_id = ANY(@attempt_ids::uuid[])
  AND seq > 0
GROUP BY attempt_id;

-- name: ExtendAttemptDeadline :one
-- Atomically extends the deadline of an active in-progress attempt.
UPDATE quiz_attempts
SET deadline_at = @deadline_at::timestamptz,
    updated_at = NOW()
WHERE id = @id AND status = 'in_progress'
RETURNING id, quiz_id, user_id, attempt_number, status, started_at, deadline_at, submitted_at,
          question_order, score, max_score, graded_at, COALESCE(metadata->>'submit_reason', '')::text AS submit_reason;

-- name: CreateProctorAction :one
INSERT INTO quiz_proctor_actions (
    id, quiz_id, attempt_id, actor_id, action, reason, delta_seconds, metadata
)
VALUES (
    @id, @quiz_id, @attempt_id, @actor_id, @action, @reason, @delta_seconds, @metadata
)
RETURNING id, quiz_id, attempt_id, actor_id, action, reason, delta_seconds, metadata, created_at;

-- name: ListProctorActionsByQuiz :many
SELECT id, quiz_id, attempt_id, actor_id, action, reason, delta_seconds, metadata, created_at
FROM quiz_proctor_actions
WHERE quiz_id = @quiz_id
ORDER BY created_at DESC, id DESC
LIMIT @page_limit;
