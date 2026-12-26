-- name: CreateFeedbackSettings :one
INSERT INTO feedback_settings (activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at, metadata, created_at, updated_at;

-- name: GetFeedbackSettings :one
SELECT activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at, metadata, created_at, updated_at
FROM feedback_settings
WHERE activity_id = $1;

-- name: LockFeedbackSettings :one
-- Changes to the settings and the questions wait for one another and for the
-- submissions under way.
SELECT activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at, metadata, created_at, updated_at
FROM feedback_settings
WHERE activity_id = $1
FOR UPDATE;

-- name: ShareFeedbackSettings :one
-- Submissions run side by side, but not while the form changes.
SELECT activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at, metadata, created_at, updated_at
FROM feedback_settings
WHERE activity_id = $1
FOR SHARE;

-- name: UpdateFeedbackSettings :one
UPDATE feedback_settings
SET anonymous = $2,
    allow_multiple = $3,
    show_summary_to_students = $4,
    open_at = $5,
    close_at = $6,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, anonymous, allow_multiple, show_summary_to_students, open_at, close_at, metadata, created_at, updated_at;

-- name: CreateFeedbackQuestion :one
-- Appends the question. The caller holds the lock of the settings.
INSERT INTO feedback_questions (id, activity_id, position, kind, prompt, required, options)
SELECT @id, @activity_id,
       (SELECT COALESCE(MAX(q.position) + 1, 0) FROM feedback_questions AS q WHERE q.activity_id = @activity_id)::int4,
       @kind, @prompt, @required, @options
RETURNING id, activity_id, position, kind, prompt, required, options, metadata, created_at, updated_at;

-- name: ListFeedbackQuestions :many
SELECT id, activity_id, position, kind, prompt, required, options, metadata, created_at, updated_at
FROM feedback_questions
WHERE activity_id = $1
ORDER BY position ASC, id ASC;

-- name: GetFeedbackQuestion :one
SELECT id, activity_id, position, kind, prompt, required, options, metadata, created_at, updated_at
FROM feedback_questions
WHERE id = $1 AND activity_id = $2;

-- name: UpdateFeedbackQuestion :one
UPDATE feedback_questions
SET kind = $3,
    prompt = $4,
    required = $5,
    options = $6,
    updated_at = NOW()
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, position, kind, prompt, required, options, metadata, created_at, updated_at;

-- name: DeleteFeedbackQuestion :execrows
DELETE FROM feedback_questions
WHERE id = $1 AND activity_id = $2;

-- name: ReorderFeedbackQuestions :execrows
UPDATE feedback_questions
SET position = array_position(@question_ids::uuid[], id) - 1, updated_at = NOW()
WHERE activity_id = @activity_id AND id = ANY(@question_ids::uuid[]);

-- name: FeedbackQuestionHasAnswers :one
SELECT EXISTS (SELECT 1 FROM feedback_answers WHERE question_id = $1);

-- name: AddFeedbackRespondent :execrows
-- Affects no row when the participant has responded before.
INSERT INTO feedback_respondents (activity_id, user_id)
VALUES ($1, $2)
ON CONFLICT (activity_id, user_id) DO NOTHING;

-- name: HasFeedbackRespondent :one
SELECT EXISTS (SELECT 1 FROM feedback_respondents WHERE activity_id = $1 AND user_id = $2);

-- name: CreateFeedbackSubmission :exec
INSERT INTO feedback_submissions (id, activity_id, user_id, submitted_at)
VALUES ($1, $2, $3, $4);

-- name: CreateFeedbackAnswer :exec
INSERT INTO feedback_answers (id, submission_id, question_id, value)
VALUES ($1, $2, $3, $4);

-- name: CountFeedbackSubmissions :one
SELECT COUNT(*)
FROM feedback_submissions
WHERE activity_id = $1;

-- name: ListFeedbackSubmissions :many
-- Newest first. Anonymous submissions come in the order of their random ids,
-- which says nothing about who sent them when.
SELECT id, activity_id, user_id, submitted_at
FROM feedback_submissions
WHERE activity_id = @activity_id
ORDER BY CASE WHEN user_id IS NOT NULL THEN submitted_at END DESC NULLS LAST, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: ListFeedbackAnswersOf :many
SELECT id, submission_id, question_id, value
FROM feedback_answers
WHERE submission_id = ANY(@submission_ids::uuid[]);

-- name: ListAllFeedbackSubmissions :many
-- Oldest first, and anonymous submissions in the order of their random ids.
SELECT id, activity_id, user_id, submitted_at
FROM feedback_submissions
WHERE activity_id = $1
ORDER BY CASE WHEN user_id IS NOT NULL THEN submitted_at END ASC NULLS LAST, id ASC;

-- name: ListAllFeedbackAnswers :many
SELECT a.id, a.submission_id, a.question_id, a.value
FROM feedback_answers AS a
JOIN feedback_questions AS q ON q.id = a.question_id
WHERE q.activity_id = $1;

-- name: CountFeedbackAnswers :many
SELECT a.question_id, COUNT(*) AS answer_count
FROM feedback_answers AS a
JOIN feedback_questions AS q ON q.id = a.question_id
WHERE q.activity_id = $1
GROUP BY a.question_id;

-- name: CountFeedbackOptionAnswers :many
SELECT a.question_id, picked.option_id::text AS option_id, COUNT(*) AS answer_count
FROM feedback_answers AS a
JOIN feedback_questions AS q ON q.id = a.question_id
CROSS JOIN LATERAL jsonb_array_elements_text(a.value -> 'option_ids') AS picked(option_id)
WHERE q.activity_id = $1 AND q.kind IN ('single_choice', 'multi_choice')
GROUP BY a.question_id, picked.option_id;

-- name: CountFeedbackRatings :many
SELECT a.question_id, (a.value ->> 'rating')::int4 AS rating, COUNT(*) AS answer_count
FROM feedback_answers AS a
JOIN feedback_questions AS q ON q.id = a.question_id
WHERE q.activity_id = $1 AND q.kind = 'rating'
GROUP BY a.question_id, (a.value ->> 'rating')::int4;

-- name: ListFeedbackTextAnswers :many
-- The latest texts of every question, at most per_question of each. The ids of
-- anonymous answers are random, so there the order says nothing.
SELECT ranked.question_id, ranked.body::text AS body
FROM (
    SELECT a.question_id, a.value ->> 'text' AS body,
           ROW_NUMBER() OVER (PARTITION BY a.question_id ORDER BY a.id DESC) AS rank
    FROM feedback_answers AS a
    JOIN feedback_questions AS q ON q.id = a.question_id
    WHERE q.activity_id = @activity_id AND q.kind IN ('short_text', 'long_text')
) AS ranked
WHERE ranked.rank <= @per_question::int
ORDER BY ranked.question_id, ranked.rank;
