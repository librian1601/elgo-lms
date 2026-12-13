-- name: CreateActivityChoice :one
INSERT INTO activity_choices (
    activity_id, allow_update, allow_multiple, show_results, show_names, open_at, close_at
)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING activity_id, allow_update, allow_multiple, show_results, show_names, open_at, close_at, metadata, created_at, updated_at;

-- name: GetActivityChoice :one
SELECT activity_id, allow_update, allow_multiple, show_results, show_names, open_at, close_at, metadata, created_at, updated_at
FROM activity_choices
WHERE activity_id = $1;

-- name: LockActivityChoice :one
SELECT activity_id, allow_update, allow_multiple, show_results, show_names, open_at, close_at, metadata, created_at, updated_at
FROM activity_choices
WHERE activity_id = $1
FOR UPDATE;

-- name: UpdateActivityChoice :one
UPDATE activity_choices
SET allow_update = $2,
    allow_multiple = $3,
    show_results = $4,
    show_names = $5,
    open_at = $6,
    close_at = $7,
    updated_at = NOW()
WHERE activity_id = $1
RETURNING activity_id, allow_update, allow_multiple, show_results, show_names, open_at, close_at, metadata, created_at, updated_at;

-- name: CreateChoiceOption :one
INSERT INTO choice_options (id, activity_id, label, max_answers, position)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, activity_id, label, max_answers, position, created_at;

-- name: ListChoiceOptions :many
SELECT id, activity_id, label, max_answers, position, created_at
FROM choice_options
WHERE activity_id = $1
ORDER BY position ASC, id ASC;

-- name: LockChoiceOptions :many
SELECT id, activity_id, label, max_answers, position, created_at
FROM choice_options
WHERE activity_id = $1
ORDER BY id ASC
FOR UPDATE;

-- name: UpdateChoiceOption :one
UPDATE choice_options
SET label = $3,
    max_answers = $4,
    position = $5
WHERE id = $1 AND activity_id = $2
RETURNING id, activity_id, label, max_answers, position, created_at;

-- name: DeleteChoiceOption :exec
DELETE FROM choice_options
WHERE id = $1 AND activity_id = $2;

-- name: ListChoiceResponses :many
SELECT id, activity_id, option_id, user_id, created_at
FROM choice_responses
WHERE activity_id = $1
ORDER BY created_at ASC, id ASC;

-- name: ListUserChoiceOptionIDs :many
SELECT option_id
FROM choice_responses
WHERE activity_id = $1 AND user_id = $2
ORDER BY created_at ASC, id ASC;

-- name: CountChoiceResponsesByOption :many
SELECT option_id, COUNT(*)::bigint AS response_count
FROM choice_responses
WHERE activity_id = $1
GROUP BY option_id;

-- name: CountChoiceResponsesByOptionExcludingUser :many
SELECT option_id, COUNT(*)::bigint AS response_count
FROM choice_responses
WHERE activity_id = $1 AND user_id <> $2
GROUP BY option_id;

-- name: DeleteUserChoiceResponses :exec
DELETE FROM choice_responses
WHERE activity_id = $1 AND user_id = $2;

-- name: CreateChoiceResponse :one
INSERT INTO choice_responses (id, activity_id, option_id, user_id)
VALUES ($1, $2, $3, $4)
RETURNING id, activity_id, option_id, user_id, created_at;

-- name: HaveChoiceResponses :one
SELECT EXISTS (
    SELECT 1
    FROM choice_responses
    WHERE activity_id = ANY(sqlc.arg(activity_ids)::uuid[])
);
