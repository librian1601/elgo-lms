-- Queries owned by platform/worker: durable ledger of background jobs paired
-- with Redis Streams.

-- name: CreateBackgroundJob :one
INSERT INTO background_jobs (
    id, job_type, status, payload, max_attempts, created_by, metadata
)
VALUES (@id, @job_type, 'queued', @payload, @max_attempts, @created_by, @metadata)
RETURNING id, job_type, status, payload, result, error_message, attempts, max_attempts,
          created_by, started_at, finished_at, metadata, created_at, updated_at;

-- name: GetBackgroundJob :one
SELECT id, job_type, status, payload, result, error_message, attempts, max_attempts,
       created_by, started_at, finished_at, metadata, created_at, updated_at
FROM background_jobs
WHERE id = @id;

-- name: MarkBackgroundJobRunning :one
UPDATE background_jobs
SET status = 'running',
    attempts = attempts + 1,
    started_at = COALESCE(started_at, NOW()),
    error_message = NULL,
    updated_at = NOW()
WHERE id = @id
  AND status IN ('queued', 'running')
RETURNING id, job_type, status, payload, result, error_message, attempts, max_attempts,
          created_by, started_at, finished_at, metadata, created_at, updated_at;

-- name: MarkBackgroundJobCompleted :one
UPDATE background_jobs
SET status = 'completed',
    result = @result,
    error_message = NULL,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = @id
  AND status = 'running'
  AND attempts = @attempts
RETURNING id, job_type, status, payload, result, error_message, attempts, max_attempts,
          created_by, started_at, finished_at, metadata, created_at, updated_at;

-- name: MarkBackgroundJobRetry :one
UPDATE background_jobs
SET status = 'queued',
    error_message = @error_message,
    updated_at = NOW()
WHERE id = @id
  AND status = 'running'
  AND attempts = @attempts
RETURNING id, job_type, status, payload, result, error_message, attempts, max_attempts,
          created_by, started_at, finished_at, metadata, created_at, updated_at;

-- name: MarkBackgroundJobFailed :one
UPDATE background_jobs
SET status = 'failed',
    error_message = @error_message,
    finished_at = NOW(),
    updated_at = NOW()
WHERE id = @id
  AND attempts = @attempts
  AND (
      (@attempts = 0 AND status = 'queued')
      OR (@attempts > 0 AND status = 'running')
  )
RETURNING id, job_type, status, payload, result, error_message, attempts, max_attempts,
          created_by, started_at, finished_at, metadata, created_at, updated_at;

-- name: ListBackgroundJobs :many
SELECT id, job_type, status, payload, result, error_message, attempts, max_attempts,
       created_by, started_at, finished_at, metadata, created_at, updated_at
FROM background_jobs
WHERE (@status::text = '' OR status = @status::text)
  AND (@job_type::text = '' OR job_type = @job_type::text)
ORDER BY created_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountBackgroundJobs :one
SELECT COUNT(*)::BIGINT
FROM background_jobs
WHERE (@status::text = '' OR status = @status::text)
  AND (@job_type::text = '' OR job_type = @job_type::text);

-- name: CountBackgroundJobsByStatus :many
SELECT status, COUNT(*)::BIGINT AS count
FROM background_jobs
GROUP BY status;
