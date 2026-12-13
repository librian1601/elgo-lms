-- Queries owned by modules/activity: activities, activity_resources and
-- activity_pages.
--
-- Soft-deleted activities are invisible to every query. Whether the course and
-- section of an activity still exist is asked of the course module.
--
-- Lock order inside a transaction: section (advisory) before activity rows.

-- name: LockSectionActivities :exec
-- Serializes the ordering of the activities of one section until commit.
SELECT pg_advisory_xact_lock(hashtextextended(@lock_name::text, 0));

-- name: CreateActivity :one
-- Appends. The caller holds LockSectionActivities, so positions cannot collide.
INSERT INTO activities (id, course_id, section_id, kind, title, summary, position, is_visible, created_by)
VALUES (
    @id, @course_id, @section_id, @kind, @title, @summary,
    (SELECT COALESCE(MAX(a.position) + 1, 0) FROM activities a
     WHERE a.section_id = @section_id AND a.deleted_at IS NULL),
    @is_visible, @created_by
)
RETURNING id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at;

-- name: CreateActivityResource :one
INSERT INTO activity_resources (activity_id, resource_type, external_url, storage_key, file_name, mime_type, file_size)
VALUES (@activity_id, @resource_type, @external_url, @storage_key, @file_name, @mime_type, @file_size)
RETURNING activity_id, resource_type, external_url, storage_key, file_name, mime_type, file_size, updated_at;

-- name: CreateActivityPage :one
INSERT INTO activity_pages (activity_id, content_format, body)
VALUES (@activity_id, @content_format, @body)
RETURNING activity_id, content_format, body, updated_at;

-- name: GetActivity :one
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE id = @id AND deleted_at IS NULL;

-- name: LockActivity :one
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: GetActivityCourseID :one
SELECT course_id
FROM activities
WHERE id = @id AND deleted_at IS NULL;

-- name: GetActivityResource :one
SELECT activity_id, resource_type, external_url, storage_key, file_name, mime_type, file_size, updated_at
FROM activity_resources
WHERE activity_id = @activity_id;

-- name: GetActivityPage :one
SELECT activity_id, content_format, body, updated_at
FROM activity_pages
WHERE activity_id = @activity_id;

-- name: ListCourseResources :many
SELECT r.activity_id, r.resource_type, r.external_url, r.storage_key, r.file_name, r.mime_type, r.file_size, r.updated_at
FROM activity_resources r
JOIN activities a ON a.id = r.activity_id
WHERE a.course_id = @course_id AND a.deleted_at IS NULL;

-- name: ListCourseActivities :many
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE course_id = @course_id AND deleted_at IS NULL
ORDER BY section_id, position, id;

-- name: ListSectionActivities :many
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE section_id = @section_id AND deleted_at IS NULL
ORDER BY position, id;

-- name: HasActiveSectionActivities :one
-- Asked by modules/course before it deletes a section.
SELECT EXISTS (
    SELECT 1 FROM activities
    WHERE section_id = @section_id AND deleted_at IS NULL
);

-- name: ListSectionActivityIDs :many
-- Every activity of a section, deleted ones included: deleting the section
-- removes them for good, with the student work kept by other modules. Served by
-- idx_activities_section_id.
SELECT id
FROM activities
WHERE section_id = @section_id
ORDER BY id;

-- name: UpdateActivity :one
UPDATE activities
SET title = @title,
    summary = @summary,
    is_visible = @is_visible,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at;

-- name: UpdateActivityResourceURL :one
UPDATE activity_resources
SET external_url = @external_url, updated_at = NOW()
WHERE activity_id = @activity_id AND resource_type = 'url'
RETURNING activity_id, resource_type, external_url, storage_key, file_name, mime_type, file_size, updated_at;

-- name: UpdateActivityPage :one
UPDATE activity_pages
SET content_format = @content_format, body = @body, updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, content_format, body, updated_at;

-- name: SoftDeleteActivity :execrows
UPDATE activities
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- name: CloseActivityGap :exec
UPDATE activities
SET position = position - 1, updated_at = NOW()
WHERE section_id = @section_id AND deleted_at IS NULL AND position > @removed_position;

-- name: ReorderActivities :execrows
-- One statement, so the new order appears atomically.
UPDATE activities
SET position = array_position(@activity_ids::uuid[], id) - 1, updated_at = NOW()
WHERE section_id = @section_id AND deleted_at IS NULL AND id = ANY(@activity_ids::uuid[]);

-- name: ListStarredActivityModules :many
SELECT module_type
FROM user_starred_activity_modules
WHERE user_id = @user_id
ORDER BY module_type;

-- name: StarActivityModule :exec
INSERT INTO user_starred_activity_modules (user_id, module_type)
VALUES (@user_id, @module_type)
ON CONFLICT (user_id, module_type) DO NOTHING;

-- name: UnstarActivityModule :exec
DELETE FROM user_starred_activity_modules
WHERE user_id = @user_id AND module_type = @module_type;
