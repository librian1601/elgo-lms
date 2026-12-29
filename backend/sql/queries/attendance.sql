-- name: CreateAttendanceSession :one
INSERT INTO attendance_sessions (
    id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code, metadata, created_at, updated_at, deleted_at;

-- name: GetAttendanceSession :one
SELECT id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code, metadata, created_at, updated_at, deleted_at
FROM attendance_sessions
WHERE id = $1 AND deleted_at IS NULL;

-- name: LockAttendanceSession :one
SELECT id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code, metadata, created_at, updated_at, deleted_at
FROM attendance_sessions
WHERE id = $1 AND deleted_at IS NULL
FOR UPDATE;

-- name: ListAttendanceSessions :many
SELECT id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code, metadata, created_at, updated_at, deleted_at
FROM attendance_sessions
WHERE activity_id = $1 AND deleted_at IS NULL
ORDER BY starts_at ASC, id ASC;

-- name: UpdateAttendanceSession :one
UPDATE attendance_sessions
SET title = $2,
    description = $3,
    starts_at = $4,
    ends_at = $5,
    allow_self_mark = $6,
    self_mark_code = $7,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, activity_id, title, description, starts_at, ends_at, allow_self_mark, self_mark_code, metadata, created_at, updated_at, deleted_at;

-- name: SoftDeleteAttendanceSession :execrows
UPDATE attendance_sessions
SET deleted_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListSessionAttendanceRecords :many
SELECT id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked
FROM attendance_records
WHERE session_id = $1
ORDER BY user_id ASC;

-- name: ListActivityAttendanceRecords :many
SELECT r.id, r.session_id, r.user_id, r.status, r.remarks, r.marked_by, r.marked_at, r.self_marked
FROM attendance_records r
JOIN attendance_sessions s ON s.id = r.session_id
WHERE s.activity_id = $1 AND s.deleted_at IS NULL
ORDER BY s.starts_at ASC, s.id ASC, r.user_id ASC;

-- name: ListUserActivityAttendanceRecords :many
SELECT r.id, r.session_id, r.user_id, r.status, r.remarks, r.marked_by, r.marked_at, r.self_marked
FROM attendance_records r
JOIN attendance_sessions s ON s.id = r.session_id
WHERE s.activity_id = $1 AND s.deleted_at IS NULL AND r.user_id = $2
ORDER BY s.starts_at ASC, s.id ASC;

-- name: GetSessionUserAttendanceRecord :one
SELECT id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked
FROM attendance_records
WHERE session_id = $1 AND user_id = $2;

-- name: UpsertAttendanceRecord :one
INSERT INTO attendance_records (
    id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (session_id, user_id) DO UPDATE
SET status = EXCLUDED.status,
    remarks = EXCLUDED.remarks,
    marked_by = EXCLUDED.marked_by,
    marked_at = EXCLUDED.marked_at,
    self_marked = EXCLUDED.self_marked
RETURNING id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked;

-- name: CreateSelfMarkAttendanceRecord :one
INSERT INTO attendance_records (
    id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked
)
VALUES ($1, $2, $3, $4, '', $5, $6, TRUE)
ON CONFLICT (session_id, user_id) DO NOTHING
RETURNING id, session_id, user_id, status, remarks, marked_by, marked_at, self_marked;

-- name: ListAttendanceSessionsForCalendar :many
SELECT id, activity_id, title, description, starts_at, ends_at
FROM attendance_sessions
WHERE activity_id = ANY(@activity_ids::uuid[])
  AND deleted_at IS NULL
  AND starts_at <= @to_at::timestamptz
  AND ends_at >= @from_at::timestamptz
ORDER BY starts_at ASC, id ASC;

