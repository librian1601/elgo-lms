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

-- ---- Text and Media Area ----

-- name: CreateActivityTextMedia :one
INSERT INTO activity_text_media (activity_id, content_html)
VALUES (@activity_id, @content_html)
RETURNING activity_id, content_html, updated_at;

-- name: GetActivityTextMedia :one
SELECT activity_id, content_html, updated_at
FROM activity_text_media
WHERE activity_id = @activity_id;

-- name: ListCourseTextMedia :many
SELECT tm.activity_id, tm.content_html, tm.updated_at
FROM activity_text_media tm
JOIN activities a ON a.id = tm.activity_id
WHERE a.course_id = @course_id AND a.deleted_at IS NULL;

-- name: UpdateActivityTextMedia :one
UPDATE activity_text_media
SET content_html = @content_html, updated_at = NOW()
WHERE activity_id = @activity_id
RETURNING activity_id, content_html, updated_at;

-- ---- Folder Files ----

-- name: CreateFolderFile :one
INSERT INTO activity_folder_files (id, activity_id, storage_key, original_filename, content_type, size_bytes, position)
VALUES (
    @id, @activity_id, @storage_key, @original_filename, @content_type, @size_bytes,
    (SELECT COALESCE(MAX(f.position) + 1, 0) FROM activity_folder_files f WHERE f.activity_id = @activity_id)
)
RETURNING id, activity_id, storage_key, original_filename, content_type, size_bytes, position, created_at;

-- name: ListFolderFiles :many
SELECT id, activity_id, storage_key, original_filename, content_type, size_bytes, position, created_at
FROM activity_folder_files
WHERE activity_id = @activity_id
ORDER BY position, id;

-- name: GetFolderFile :one
SELECT id, activity_id, storage_key, original_filename, content_type, size_bytes, position, created_at
FROM activity_folder_files
WHERE id = @id AND activity_id = @activity_id;

-- name: DeleteFolderFile :one
DELETE FROM activity_folder_files
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, storage_key, original_filename, content_type, size_bytes, position, created_at;

-- name: CloseFolderFileGap :exec
UPDATE activity_folder_files
SET position = position - 1
WHERE activity_id = @activity_id AND position > @removed_position;

-- name: ReorderFolderFiles :execrows
UPDATE activity_folder_files
SET position = array_position(@file_ids::uuid[], id) - 1
WHERE activity_id = @activity_id AND id = ANY(@file_ids::uuid[]);

-- ---- Book Chapters ----

-- name: CreateBookChapter :one
INSERT INTO activity_book_chapters (id, activity_id, title, content_html, is_subchapter, position, hidden)
VALUES (
    @id, @activity_id, @title, @content_html, @is_subchapter,
    (SELECT COALESCE(MAX(c.position) + 1, 0) FROM activity_book_chapters c WHERE c.activity_id = @activity_id),
    @hidden
)
RETURNING id, activity_id, title, content_html, is_subchapter, position, hidden, created_at, updated_at;

-- name: ListBookChapters :many
SELECT id, activity_id, title, content_html, is_subchapter, position, hidden, created_at, updated_at
FROM activity_book_chapters
WHERE activity_id = @activity_id
ORDER BY position, id;

-- name: LockBookChapter :one
SELECT id, activity_id, title, content_html, is_subchapter, position, hidden, created_at, updated_at
FROM activity_book_chapters
WHERE id = @id AND activity_id = @activity_id
FOR UPDATE;

-- name: UpdateBookChapter :one
UPDATE activity_book_chapters
SET title = @title,
    content_html = @content_html,
    is_subchapter = @is_subchapter,
    hidden = @hidden,
    updated_at = NOW()
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, title, content_html, is_subchapter, position, hidden, created_at, updated_at;

-- name: DeleteBookChapter :one
DELETE FROM activity_book_chapters
WHERE id = @id AND activity_id = @activity_id
RETURNING id, activity_id, title, content_html, is_subchapter, position, hidden, created_at, updated_at;

-- name: CloseBookChapterGap :exec
UPDATE activity_book_chapters
SET position = position - 1, updated_at = NOW()
WHERE activity_id = @activity_id AND position > @removed_position;

-- name: ReorderBookChapters :execrows
UPDATE activity_book_chapters
SET position = array_position(@chapter_ids::uuid[], id) - 1, updated_at = NOW()
WHERE activity_id = @activity_id AND id = ANY(@chapter_ids::uuid[]);

-- ---- Safe Inline Course Media ----

-- name: CreateCourseMedia :one
INSERT INTO course_media (id, course_id, filename, storage_key, content_type, size_bytes, width, height, uploaded_by)
VALUES (@id, @course_id, @filename, @storage_key, @content_type, @size_bytes, @width, @height, @uploaded_by)
RETURNING id, course_id, filename, storage_key, content_type, size_bytes, width, height, uploaded_by, created_at;

-- name: GetCourseMediaByFilename :one
SELECT id, course_id, filename, storage_key, content_type, size_bytes, width, height, uploaded_by, created_at
FROM course_media
WHERE filename = @filename;

-- name: DeleteCourseMedia :one
DELETE FROM course_media
WHERE id = @id
RETURNING storage_key;

-- name: ListReferencedActivityStorageKeys :many
SELECT storage_key::text AS storage_key
FROM activity_resources
WHERE storage_key IS NOT NULL
UNION
SELECT storage_key::text AS storage_key
FROM activity_folder_files
UNION
SELECT storage_key::text AS storage_key
FROM course_media;
