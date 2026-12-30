-- Queries owned by modules/activity: activities, activity_resources and
-- activity_pages.
--
-- Soft-deleted activities are invisible to every query. Whether the course and
-- section of an activity still exist is asked of the course module.
--
-- Lock order inside a transaction: placement of one activity (advisory), then
-- sections (advisory, in ascending order of their id when there are two), then
-- the course row, then activity rows.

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

-- name: PlaceActivityInSection :execrows
-- Takes the activity out of its section and into another one. The caller holds
-- LockSectionActivities on both and renumbers them in the same transaction.
UPDATE activities
SET section_id = @section_id, position = @position, updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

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

-- name: ListCourseMediaForTransfer :many
SELECT id, course_id, filename, storage_key, content_type, size_bytes, width, height, uploaded_by, created_at
FROM course_media
WHERE course_id = @course_id
ORDER BY created_at ASC, id ASC;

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

-- Recycle bin -----------------------------------------------------------------
-- For modules/trash, through activity.Repository. Unlike every query above,
-- these read and change deleted activities. Whether the section and course of
-- one are live is asked of the course module.

-- name: ListDeletedActivities :many
SELECT id, course_id, section_id, kind, title, deleted_at::timestamptz AS deleted_at
FROM activities
WHERE deleted_at IS NOT NULL
  AND (@search_pattern::text = '' OR title ILIKE @search_pattern::text)
ORDER BY deleted_at DESC, id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountDeletedActivities :one
SELECT COUNT(*)
FROM activities
WHERE deleted_at IS NOT NULL
  AND (@search_pattern::text = '' OR title ILIKE @search_pattern::text);

-- name: ListActivitiesDeletedBefore :many
-- Oldest first, the order purges go in.
SELECT id
FROM activities
WHERE deleted_at IS NOT NULL AND deleted_at < @before::timestamptz
ORDER BY deleted_at, id
LIMIT @page_limit;

-- name: GetDeletedActivity :one
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: LockDeletedActivity :one
SELECT id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at
FROM activities
WHERE id = @id AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: RestoreActivity :one
-- Appends the activity after the live ones of its section. The caller holds
-- LockSectionActivities, so positions cannot collide.
UPDATE activities
SET deleted_at = NULL,
    updated_at = NOW(),
    position = (
        SELECT COALESCE(MAX(a.position) + 1, 0) FROM activities a
        WHERE a.section_id = @section_id AND a.deleted_at IS NULL
    )
WHERE activities.id = @id AND activities.section_id = @section_id AND activities.deleted_at IS NOT NULL
RETURNING id, course_id, section_id, kind, title, summary, position, is_visible, created_by, created_at, updated_at;

-- name: PurgeActivity :execrows
-- Its details, submissions, attempts, threads, responses and records go with it,
-- by ON DELETE CASCADE.
DELETE FROM activities
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListScopeActivities :many
-- Every activity, deleted or not, named or inside the sections or courses.
SELECT id, course_id, section_id, kind
FROM activities
WHERE id = ANY(@activity_ids::uuid[])
   OR section_id = ANY(@section_ids::uuid[])
   OR course_id = ANY(@course_ids::uuid[]);

-- name: ListScopeActivityFiles :many
-- The stored files of those activities: file resources and folder files.
SELECT a.id AS activity_id, a.course_id, a.section_id,
       r.storage_key::text AS storage_key, r.file_size::bigint AS size_bytes
FROM activity_resources r
JOIN activities a ON a.id = r.activity_id
WHERE r.storage_key IS NOT NULL
  AND (a.id = ANY(@activity_ids::uuid[])
       OR a.section_id = ANY(@section_ids::uuid[])
       OR a.course_id = ANY(@course_ids::uuid[]))
UNION ALL
SELECT a.id AS activity_id, a.course_id, a.section_id,
       f.storage_key::text AS storage_key, f.size_bytes::bigint AS size_bytes
FROM activity_folder_files f
JOIN activities a ON a.id = f.activity_id
WHERE a.id = ANY(@activity_ids::uuid[])
   OR a.section_id = ANY(@section_ids::uuid[])
   OR a.course_id = ANY(@course_ids::uuid[]);

-- name: ListScopeCourseMediaFiles :many
-- The inline images of the courses, which belong to no activity.
SELECT course_id, storage_key, size_bytes
FROM course_media
WHERE course_id = ANY(@course_ids::uuid[]);

-- name: ListActivityAuthors :many
-- Which of user_ids created an activity or uploaded course media, deleted
-- activities included: both keep them from being purged (ON DELETE RESTRICT).
SELECT created_by AS user_id
FROM activities
WHERE created_by = ANY(@user_ids::uuid[])
UNION
SELECT uploaded_by AS user_id
FROM course_media
WHERE uploaded_by = ANY(@user_ids::uuid[]);

-- Calendar --------------------------------------------------------------------

-- name: ListActivitiesForCalendar :many
-- Live activities of the requested courses and calendar-capable kinds.
-- Visibility filtering (including section visibility) is enforced in Go per course.
SELECT id, course_id, section_id, kind, title, summary, is_visible
FROM activities
WHERE course_id = ANY(@course_ids::uuid[])
  AND kind = ANY(@kinds::text[])
  AND deleted_at IS NULL
ORDER BY course_id ASC, section_id ASC, position ASC, id ASC;
