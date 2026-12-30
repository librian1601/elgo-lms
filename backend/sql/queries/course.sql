-- Queries owned by modules/course: categories, courses, course_sections and
-- enrollments.
--
-- Soft-deleted categories, courses and sections are invisible to every query.
-- Enrollments have no deleted_at: reads join their course, and writes run only
-- after LockCourse, which skips deleted courses.
--
-- Lock order inside a transaction: category tree (advisory) before category rows;
-- a course row before a category row.

-- Categories ------------------------------------------------------------------

-- name: ListCategories :many
SELECT id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at
FROM categories
WHERE deleted_at IS NULL
ORDER BY sort_order, name, id;

-- name: GetCategory :one
SELECT id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at
FROM categories
WHERE id = @id AND deleted_at IS NULL;

-- name: LockCategoryTree :exec
-- Serializes changes to the shape of the tree, so that two concurrent moves
-- cannot form a cycle. Released at the end of the transaction.
SELECT pg_advisory_xact_lock(hashtextextended('course.category_tree', 0));

-- name: LockCategoryForShare :one
-- Keeps the category from being deleted while something is placed in it.
SELECT id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at
FROM categories
WHERE id = @id AND deleted_at IS NULL
FOR SHARE;

-- name: LockCategoryForUpdate :one
SELECT id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at
FROM categories
WHERE id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: CreateCategory :one
INSERT INTO categories (id, parent_id, name, slug, description, sort_order, is_visible)
VALUES (@id, @parent_id, @name, @slug, @description, @sort_order, @is_visible)
RETURNING id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at;

-- name: UpdateCategory :one
UPDATE categories
SET parent_id = @parent_id,
    name = @name,
    slug = @slug,
    description = @description,
    sort_order = @sort_order,
    is_visible = @is_visible,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, parent_id, name, slug, description, sort_order, is_visible, created_at, updated_at;

-- name: SoftDeleteCategory :execrows
UPDATE categories
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- name: CountActiveSubcategories :one
SELECT COUNT(*)
FROM categories
WHERE parent_id = @category_id::uuid AND deleted_at IS NULL;

-- name: CountActiveCoursesInCategory :one
SELECT COUNT(*)
FROM courses
WHERE category_id = @category_id AND deleted_at IS NULL;

-- name: ListCategoryAncestorIDs :many
-- Nearest first, without the category itself. The depth bound stops a cycle from
-- looping forever.
WITH RECURSIVE chain AS (
    SELECT start.id, start.parent_id, 0 AS depth
    FROM categories start
    WHERE start.id = @id AND start.deleted_at IS NULL
    UNION ALL
    SELECT parent.id, parent.parent_id, chain.depth + 1
    FROM categories parent
    JOIN chain ON parent.id = chain.parent_id
    WHERE parent.deleted_at IS NULL AND chain.depth < @max_depth::int
)
SELECT chain.id
FROM chain
WHERE chain.depth > 0
ORDER BY chain.depth;

-- name: GetCategorySubtreeHeight :one
-- Number of levels below the category; 0 for a leaf.
WITH RECURSIVE subtree AS (
    SELECT start.id, 0 AS depth
    FROM categories start
    WHERE start.id = @id AND start.deleted_at IS NULL
    UNION ALL
    SELECT child.id, subtree.depth + 1
    FROM categories child
    JOIN subtree ON child.parent_id = subtree.id
    WHERE child.deleted_at IS NULL AND subtree.depth < @max_depth::int
)
SELECT COALESCE(MAX(subtree.depth), 0)::int AS height
FROM subtree;

-- name: ListCategorySubtreeIDs :many
-- The given categories and everything below them.
WITH RECURSIVE subtree AS (
    SELECT start.id, 0 AS depth
    FROM categories start
    WHERE start.id = ANY(@ids::uuid[]) AND start.deleted_at IS NULL
    UNION ALL
    SELECT child.id, subtree.depth + 1
    FROM categories child
    JOIN subtree ON child.parent_id = subtree.id
    WHERE child.deleted_at IS NULL AND subtree.depth < @max_depth::int
)
SELECT DISTINCT subtree.id
FROM subtree;

-- Courses ---------------------------------------------------------------------

-- name: GetCourse :one
SELECT id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
       start_date, end_date, image_storage_key,
       course_format, hidden_sections, course_layout,
       force_language, announcements_count, show_grades, show_activity_dates,
       max_upload_bytes, completion_enabled, show_completion_conditions,
       group_mode, force_group_mode,
       self_enrol_enabled, enrollment_key, max_students, created_by, created_at, updated_at
FROM courses
WHERE id = @id AND deleted_at IS NULL;

-- name: GetCourseByImageKey :one
SELECT id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
       start_date, end_date, image_storage_key,
       course_format, hidden_sections, course_layout,
       force_language, announcements_count, show_grades, show_activity_dates,
       max_upload_bytes, completion_enabled, show_completion_conditions,
       group_mode, force_group_mode,
       self_enrol_enabled, enrollment_key, max_students, created_by, created_at, updated_at
FROM courses
WHERE image_storage_key = @image_storage_key::text AND deleted_at IS NULL;

-- name: LockCourse :one
-- Serializes enrolments (and so the capacity check), section ordering and state
-- changes of one course until the transaction ends.
SELECT id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
       start_date, end_date, image_storage_key,
       course_format, hidden_sections, course_layout,
       force_language, announcements_count, show_grades, show_activity_dates,
       max_upload_bytes, completion_enabled, show_completion_conditions,
       group_mode, force_group_mode,
       self_enrol_enabled, enrollment_key, max_students, created_by, created_at, updated_at
FROM courses
WHERE id = @id AND deleted_at IS NULL
FOR UPDATE;

-- name: GetCourseCategoryID :one
SELECT category_id
FROM courses
WHERE id = @id AND deleted_at IS NULL;

-- name: CourseCodeExists :one
SELECT EXISTS (
    SELECT 1
    FROM courses
    WHERE UPPER(code) = UPPER(@code::text)
      AND deleted_at IS NULL
);

-- name: ListCourses :many
-- A course is listed if it is public, published and visible; if the viewer has
-- course:edit covering it (even when draft, private or hidden); or if it is
-- visible and the viewer has scoped course:read or an active/completed enrolment.
SELECT c.id, c.category_id, c.code, c.id_number, c.title, c.short_name, c.summary, c.status, c.visibility, c.visible,
       c.start_date, c.end_date, c.image_storage_key,
       c.course_format, c.hidden_sections, c.course_layout,
       c.force_language, c.announcements_count, c.show_grades, c.show_activity_dates,
       c.max_upload_bytes, c.completion_enabled, c.show_completion_conditions,
       c.group_mode, c.force_group_mode,
       c.self_enrol_enabled, c.enrollment_key, c.max_students, c.created_by, c.created_at, c.updated_at
FROM courses c
WHERE c.deleted_at IS NULL
  AND (
      (c.status = 'published' AND c.visibility = 'public' AND c.visible = TRUE)
      OR @see_all::boolean
      OR c.category_id = ANY(@edit_category_ids::uuid[])
      OR c.id = ANY(@edit_course_ids::uuid[])
      OR (
          c.visible = TRUE
          AND (
              c.category_id = ANY(@read_category_ids::uuid[])
              OR c.id = ANY(@read_course_ids::uuid[])
              OR EXISTS (
                  SELECT 1 FROM enrollments e
                  WHERE e.course_id = c.id AND e.user_id = @viewer_id AND e.status IN ('active', 'completed')
              )
          )
      )
  )
  AND (sqlc.narg('category_id')::uuid IS NULL OR c.category_id = sqlc.narg('category_id')::uuid)
  AND (@status::text = '' OR c.status = @status::text)
  AND (
      @search_pattern::text = ''
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
      OR c.short_name ILIKE @search_pattern::text
      OR COALESCE(c.id_number, '') ILIKE @search_pattern::text
  )
ORDER BY c.created_at DESC, c.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountCourses :one
SELECT COUNT(*)
FROM courses c
WHERE c.deleted_at IS NULL
  AND (
      (c.status = 'published' AND c.visibility = 'public' AND c.visible = TRUE)
      OR @see_all::boolean
      OR c.category_id = ANY(@edit_category_ids::uuid[])
      OR c.id = ANY(@edit_course_ids::uuid[])
      OR (
          c.visible = TRUE
          AND (
              c.category_id = ANY(@read_category_ids::uuid[])
              OR c.id = ANY(@read_course_ids::uuid[])
              OR EXISTS (
                  SELECT 1 FROM enrollments e
                  WHERE e.course_id = c.id AND e.user_id = @viewer_id AND e.status IN ('active', 'completed')
              )
          )
      )
  )
  AND (sqlc.narg('category_id')::uuid IS NULL OR c.category_id = sqlc.narg('category_id')::uuid)
  AND (@status::text = '' OR c.status = @status::text)
  AND (
      @search_pattern::text = ''
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
      OR c.short_name ILIKE @search_pattern::text
      OR COALESCE(c.id_number, '') ILIKE @search_pattern::text
  );

-- name: ListMyCourses :many
SELECT c.id, c.category_id, c.code, c.id_number, c.title, c.short_name, c.summary, c.status, c.visibility, c.visible,
       c.start_date, c.end_date, c.image_storage_key,
       c.course_format, c.hidden_sections, c.course_layout,
       c.force_language, c.announcements_count, c.show_grades, c.show_activity_dates,
       c.max_upload_bytes, c.completion_enabled, c.show_completion_conditions,
       c.group_mode, c.force_group_mode,
       c.self_enrol_enabled, c.enrollment_key, c.max_students, c.created_by, c.created_at, c.updated_at
FROM courses c
WHERE c.deleted_at IS NULL
  AND (
      c.created_by = @user_id
      OR c.id = ANY(@teaching_course_ids::uuid[])
      OR (
          c.visible = TRUE
          AND EXISTS (
              SELECT 1 FROM enrollments e
              WHERE e.course_id = c.id AND e.user_id = @user_id AND e.status = 'active'
          )
      )
  )
ORDER BY c.created_at DESC, c.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountMyCourses :one
SELECT COUNT(*)
FROM courses c
WHERE c.deleted_at IS NULL
  AND (
      c.created_by = @user_id
      OR c.id = ANY(@teaching_course_ids::uuid[])
      OR (
          c.visible = TRUE
          AND EXISTS (
              SELECT 1 FROM enrollments e
              WHERE e.course_id = c.id AND e.user_id = @user_id AND e.status = 'active'
          )
      )
  );

-- name: CreateCourse :one
INSERT INTO courses (
    id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
    start_date, end_date, image_storage_key,
    course_format, hidden_sections, course_layout,
    force_language, announcements_count, show_grades, show_activity_dates,
    max_upload_bytes, completion_enabled, show_completion_conditions,
    group_mode, force_group_mode,
    self_enrol_enabled, enrollment_key, max_students, created_by
)
VALUES (
    @id, @category_id, @code, @id_number, @title, @short_name, @summary, @status, @visibility, @visible,
    @start_date, @end_date, @image_storage_key,
    @course_format, @hidden_sections, @course_layout,
    @force_language, @announcements_count, @show_grades, @show_activity_dates,
    @max_upload_bytes, @completion_enabled, @show_completion_conditions,
    @group_mode, @force_group_mode,
    @self_enrol_enabled, @enrollment_key, @max_students, @created_by
)
RETURNING id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
          start_date, end_date, image_storage_key,
          course_format, hidden_sections, course_layout,
          force_language, announcements_count, show_grades, show_activity_dates,
          max_upload_bytes, completion_enabled, show_completion_conditions,
          group_mode, force_group_mode,
          self_enrol_enabled, enrollment_key, max_students, created_by, created_at, updated_at;

-- name: UpdateCourse :one
UPDATE courses
SET category_id = @category_id,
    code = @code,
    id_number = @id_number,
    title = @title,
    short_name = @short_name,
    summary = @summary,
    status = @status,
    visibility = @visibility,
    visible = @visible,
    start_date = @start_date,
    end_date = @end_date,
    image_storage_key = @image_storage_key,
    course_format = @course_format,
    hidden_sections = @hidden_sections,
    course_layout = @course_layout,
    force_language = @force_language,
    announcements_count = @announcements_count,
    show_grades = @show_grades,
    show_activity_dates = @show_activity_dates,
    max_upload_bytes = @max_upload_bytes,
    completion_enabled = @completion_enabled,
    show_completion_conditions = @show_completion_conditions,
    group_mode = @group_mode,
    force_group_mode = @force_group_mode,
    self_enrol_enabled = @self_enrol_enabled,
    enrollment_key = @enrollment_key,
    max_students = @max_students,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, category_id, code, id_number, title, short_name, summary, status, visibility, visible,
          start_date, end_date, image_storage_key,
          course_format, hidden_sections, course_layout,
          force_language, announcements_count, show_grades, show_activity_dates,
          max_upload_bytes, completion_enabled, show_completion_conditions,
          group_mode, force_group_mode,
          self_enrol_enabled, enrollment_key, max_students, created_by, created_at, updated_at;

-- name: SoftDeleteCourse :execrows
UPDATE courses
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- Course Tags -----------------------------------------------------------------

-- name: ListCourseTags :many
SELECT t.name
FROM course_tag_assignments cta
JOIN course_tags t ON t.id = cta.tag_id
WHERE cta.course_id = @course_id
ORDER BY cta.position;

-- name: ListCourseTagsByCourseIDs :many
SELECT cta.course_id, t.name
FROM course_tag_assignments cta
JOIN course_tags t ON t.id = cta.tag_id
WHERE cta.course_id = ANY(@course_ids::uuid[])
ORDER BY cta.course_id, cta.position;

-- name: DeleteCourseTags :exec
DELETE FROM course_tag_assignments
WHERE course_id = @course_id;

-- name: EnsureCourseTag :one
-- Returns the tag spelled like name in any case, creating it if needed. The
-- no-op update locks an existing tag, so the id stays valid until commit.
INSERT INTO course_tags (id, name)
VALUES (@id, @name)
ON CONFLICT (name_key) DO UPDATE SET name = course_tags.name
RETURNING id;

-- name: AddCourseTag :exec
INSERT INTO course_tag_assignments (course_id, tag_id, position)
VALUES (@course_id, @tag_id, @position);

-- name: SearchCourseTags :many
-- Tags currently assigned to at least one non-deleted course whose lowercase
-- name starts with prefix_pattern (wildcards escaped, trailing %).
SELECT t.name
FROM course_tags t
WHERE t.name_key LIKE @prefix_pattern::text
  AND EXISTS (
      SELECT 1
      FROM course_tag_assignments cta
      JOIN courses c ON c.id = cta.course_id
      WHERE cta.tag_id = t.id AND c.deleted_at IS NULL
  )
ORDER BY t.name_key
LIMIT @max_results;

-- Sections --------------------------------------------------------------------

-- name: ListSections :many
SELECT s.id, s.course_id, s.title, s.summary, s.position, s.is_visible, s.created_at, s.updated_at
FROM course_sections s
JOIN courses c ON c.id = s.course_id AND c.deleted_at IS NULL
WHERE s.course_id = @course_id AND s.deleted_at IS NULL
ORDER BY s.position, s.id;

-- name: GetSection :one
SELECT s.id, s.course_id, s.title, s.summary, s.position, s.is_visible, s.created_at, s.updated_at
FROM course_sections s
JOIN courses c ON c.id = s.course_id AND c.deleted_at IS NULL
WHERE s.id = @id AND s.course_id = @course_id AND s.deleted_at IS NULL;

-- name: ShareLockCourse :one
-- For modules/activity, in the transaction that adds an activity: waits for a
-- change of the course in progress, which holds LockCourse, and keeps the next
-- one waiting until commit. Read the section in a later statement, whose
-- snapshot sees what the change committed.
SELECT id
FROM courses
WHERE id = @id AND deleted_at IS NULL
FOR KEY SHARE;

-- name: CreateSection :one
-- Appends. The caller holds LockCourse, so positions cannot collide.
INSERT INTO course_sections (id, course_id, title, summary, position, is_visible)
VALUES (
    @id, @course_id, @title, @summary,
    (SELECT COALESCE(MAX(s.position) + 1, 0) FROM course_sections s
     WHERE s.course_id = @course_id AND s.deleted_at IS NULL),
    @is_visible
)
RETURNING id, course_id, title, summary, position, is_visible, created_at, updated_at;

-- name: UpdateSection :one
UPDATE course_sections
SET title = @title,
    summary = @summary,
    is_visible = @is_visible,
    updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL
RETURNING id, course_id, title, summary, position, is_visible, created_at, updated_at;

-- name: SoftDeleteSection :execrows
-- The row stays, with the deleted activities that still point at it and the
-- student work kept under them.
UPDATE course_sections
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL;

-- name: CloseSectionGap :exec
UPDATE course_sections
SET position = position - 1, updated_at = NOW()
WHERE course_id = @course_id AND deleted_at IS NULL AND position > @removed_position;

-- name: ReorderSections :execrows
-- One statement, so the new order appears atomically.
UPDATE course_sections
SET position = array_position(@section_ids::uuid[], id) - 1, updated_at = NOW()
WHERE course_id = @course_id AND deleted_at IS NULL AND id = ANY(@section_ids::uuid[]);

-- Enrollments -----------------------------------------------------------------

-- name: ListEnrollments :many
-- group_id keeps the members of one group. restrict_to_groups keeps the users
-- who share one of visible_group_ids, for callers who see their own groups only.
SELECT e.id, e.course_id, e.user_id, e.role_slug, e.status, e.enrol_method, e.cohort_sync_id,
       e.enrolled_by, e.created_at, e.updated_at
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id
  AND (sqlc.narg(group_id)::uuid IS NULL OR EXISTS (
      SELECT 1 FROM course_group_members gm
      WHERE gm.group_id = sqlc.narg(group_id)::uuid AND gm.user_id = e.user_id
  ))
  AND (NOT @restrict_to_groups::bool OR EXISTS (
      SELECT 1 FROM course_group_members gm
      WHERE gm.group_id = ANY(@visible_group_ids::uuid[]) AND gm.user_id = e.user_id
  ))
ORDER BY e.created_at, e.id
LIMIT @page_limit OFFSET @page_offset;

-- name: CountEnrollments :one
SELECT COUNT(*)
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id
  AND (sqlc.narg(group_id)::uuid IS NULL OR EXISTS (
      SELECT 1 FROM course_group_members gm
      WHERE gm.group_id = sqlc.narg(group_id)::uuid AND gm.user_id = e.user_id
  ))
  AND (NOT @restrict_to_groups::bool OR EXISTS (
      SELECT 1 FROM course_group_members gm
      WHERE gm.group_id = ANY(@visible_group_ids::uuid[]) AND gm.user_id = e.user_id
  ));

-- name: GetEnrollment :one
SELECT e.id, e.course_id, e.user_id, e.role_slug, e.status, e.enrol_method, e.cohort_sync_id,
       e.enrolled_by, e.created_at, e.updated_at
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.id = @id AND e.course_id = @course_id;

-- name: GetEnrollmentByUser :one
SELECT e.id, e.course_id, e.user_id, e.role_slug, e.status, e.enrol_method, e.cohort_sync_id,
       e.enrolled_by, e.created_at, e.updated_at
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id AND e.user_id = @user_id;

-- name: ListEnrolledUserIDs :many
SELECT e.user_id
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id;

-- name: ListActiveStudentIDs :many
-- The students of a live course whose enrolment is active, for the gradebook.
SELECT e.user_id
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id AND e.role_slug = 'student' AND e.status = 'active'
ORDER BY e.created_at, e.id;

-- name: CountOccupiedSeats :one
-- Students who hold a seat against max_students. Call it under LockCourse.
SELECT COUNT(*)
FROM enrollments
WHERE course_id = @course_id AND role_slug = 'student' AND status <> 'suspended';

-- name: CreateEnrollment :one
INSERT INTO enrollments (id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by)
VALUES (@id, @course_id, @user_id, @role_slug, @status, @enrol_method, @cohort_sync_id, @enrolled_by)
RETURNING id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by,
          created_at, updated_at;

-- name: UpdateEnrollment :one
UPDATE enrollments
SET role_slug = @role_slug, status = @status, updated_at = NOW()
WHERE id = @id AND course_id = @course_id
RETURNING id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by,
          created_at, updated_at;

-- name: DeleteEnrollment :execrows
DELETE FROM enrollments
WHERE id = @id AND course_id = @course_id;

-- name: ListEnrollmentsByCohortSync :many
SELECT id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by,
       created_at, updated_at
FROM enrollments
WHERE course_id = @course_id
  AND enrol_method = 'cohort_sync'
  AND cohort_sync_id = @cohort_sync_id::uuid
ORDER BY created_at, id;

-- name: ListEnrollmentsByCohortSyncAndUsers :many
SELECT id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by,
       created_at, updated_at
FROM enrollments
WHERE course_id = @course_id
  AND enrol_method = 'cohort_sync'
  AND cohort_sync_id = @cohort_sync_id::uuid
  AND user_id = ANY(@user_ids::uuid[])
ORDER BY created_at, id;

-- name: ReassignCohortSyncEnrollment :one
UPDATE enrollments
SET cohort_sync_id = @new_cohort_sync_id::uuid,
    role_slug = @role_slug,
    updated_at = NOW()
WHERE id = @id
  AND course_id = @course_id
  AND enrol_method = 'cohort_sync'
RETURNING id, course_id, user_id, role_slug, status, enrol_method, cohort_sync_id, enrolled_by,
          created_at, updated_at;

-- name: ListReferencedCourseImageStorageKeys :many
SELECT image_storage_key::text AS storage_key
FROM courses
WHERE image_storage_key IS NOT NULL;

-- ---- groups ----

-- name: ListCourseGroups :many
-- The live groups of a live course with their member counts, in one pass.
-- only_mine keeps the groups viewer_id belongs to.
SELECT g.id, g.course_id, g.name, g.id_number, g.description, g.created_by, g.created_at, g.updated_at,
       COUNT(m.user_id)::bigint AS member_count,
       COALESCE(BOOL_OR(m.user_id = @viewer_id::uuid), FALSE)::boolean AS is_member
FROM course_groups g
JOIN courses c ON c.id = g.course_id AND c.deleted_at IS NULL
LEFT JOIN course_group_members m ON m.group_id = g.id
WHERE g.course_id = @course_id AND g.deleted_at IS NULL
GROUP BY g.id
HAVING NOT @only_mine::bool OR COALESCE(BOOL_OR(m.user_id = @viewer_id::uuid), FALSE)
ORDER BY LOWER(g.name), g.id;

-- name: GetCourseGroup :one
SELECT g.id, g.course_id, g.name, g.id_number, g.description, g.created_by, g.created_at, g.updated_at,
       (SELECT COUNT(*) FROM course_group_members m WHERE m.group_id = g.id)::bigint AS member_count,
       EXISTS (
           SELECT 1 FROM course_group_members m WHERE m.group_id = g.id AND m.user_id = @viewer_id::uuid
       ) AS is_member
FROM course_groups g
JOIN courses c ON c.id = g.course_id AND c.deleted_at IS NULL
WHERE g.id = @id AND g.course_id = @course_id AND g.deleted_at IS NULL;

-- name: LockCourseGroup :one
-- Serializes the membership changes of one group until commit.
SELECT g.id
FROM course_groups g
WHERE g.id = @id AND g.course_id = @course_id AND g.deleted_at IS NULL
FOR UPDATE;

-- name: CreateCourseGroup :one
INSERT INTO course_groups (id, course_id, name, id_number, description, created_by)
VALUES (@id, @course_id, @name, sqlc.narg(id_number), @description, sqlc.narg(created_by))
RETURNING id, course_id, name, id_number, description, created_by, created_at, updated_at;

-- name: UpdateCourseGroup :one
UPDATE course_groups
SET name = @name,
    id_number = sqlc.narg(id_number),
    description = @description,
    updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL
RETURNING id, course_id, name, id_number, description, created_by, created_at, updated_at;

-- name: SoftDeleteCourseGroup :execrows
UPDATE course_groups
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND course_id = @course_id AND deleted_at IS NULL;

-- name: ClearCourseGroupMembers :exec
DELETE FROM course_group_members
WHERE group_id = @group_id;

-- name: ListCourseGroupNames :many
-- Lower-cased names of the live groups, which auto-assign must not reuse.
SELECT LOWER(name)::text AS name
FROM course_groups
WHERE course_id = @course_id AND deleted_at IS NULL;

-- name: ListCourseGroupMembers :many
-- With the course role of each member; empty when the enrolment is gone.
SELECT m.user_id, m.added_at, COALESCE(e.role_slug, '')::text AS role_slug
FROM course_group_members m
JOIN course_groups g ON g.id = m.group_id
LEFT JOIN enrollments e ON e.course_id = g.course_id AND e.user_id = m.user_id
WHERE m.group_id = @group_id
ORDER BY m.added_at, m.user_id;

-- name: AddCourseGroupMembers :execrows
-- Idempotent: users already in the group are left as they are.
INSERT INTO course_group_members (group_id, user_id)
SELECT @group_id::uuid, member_id
FROM unnest(@user_ids::uuid[]) AS member_id
ON CONFLICT (group_id, user_id) DO NOTHING;

-- name: RemoveCourseGroupMember :execrows
DELETE FROM course_group_members
WHERE group_id = @group_id AND user_id = @user_id;

-- name: RemoveUserFromCourseGroups :exec
-- On unenrolment the user leaves every group of the course, deleted ones
-- included, so that no membership outlives the enrolment.
DELETE FROM course_group_members m
USING course_groups g
WHERE m.group_id = g.id AND g.course_id = @course_id AND m.user_id = @user_id;

-- name: ListUserCourseGroupIDs :many
SELECT g.id
FROM course_groups g
JOIN course_group_members m ON m.group_id = g.id
WHERE g.course_id = @course_id AND g.deleted_at IS NULL AND m.user_id = @user_id
ORDER BY g.id;

-- name: ListCourseGroupMemberIDs :many
-- The members of a live group of a live course, oldest membership first.
SELECT m.user_id
FROM course_group_members m
JOIN course_groups g ON g.id = m.group_id AND g.deleted_at IS NULL
JOIN courses c ON c.id = g.course_id AND c.deleted_at IS NULL
WHERE g.id = @group_id AND g.course_id = @course_id
ORDER BY m.added_at, m.user_id;

-- name: ListGroupedUserIDs :many
-- Users who belong to at least one live group of the course.
SELECT DISTINCT m.user_id
FROM course_group_members m
JOIN course_groups g ON g.id = m.group_id
WHERE g.course_id = @course_id AND g.deleted_at IS NULL;

-- name: ListActivelyEnrolledAmong :many
-- Which of user_ids hold an active enrolment in the course, in any role.
SELECT e.user_id
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id AND e.status = 'active' AND e.user_id = ANY(@user_ids::uuid[]);

-- Recycle bin -----------------------------------------------------------------
-- For modules/trash, through course.Repository. Unlike every query above, these
-- read and change deleted rows: they list the categories, courses and sections
-- an administrator deleted, bring them back, or remove them for good. Purges
-- run inside the recycle bin's transaction.

-- name: ListDeletedCourses :many
-- code_taken: a live course now holds the code, or the ID number, which only a
-- live course may hold.
SELECT c.id, c.category_id, c.code, c.title, c.deleted_at::timestamptz AS deleted_at,
       cat.name AS category_name,
       (cat.deleted_at IS NULL)::boolean AS category_live,
       EXISTS (
           SELECT 1 FROM courses o
           WHERE o.deleted_at IS NULL AND o.id <> c.id
             AND (UPPER(o.code) = UPPER(c.code)
                  OR (COALESCE(c.id_number, '') <> '' AND LOWER(o.id_number) = LOWER(c.id_number)))
       )::boolean AS code_taken
FROM courses c
JOIN categories cat ON cat.id = c.category_id
WHERE c.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
  )
ORDER BY c.deleted_at DESC, c.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountDeletedCourses :one
SELECT COUNT(*)
FROM courses c
WHERE c.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
  );

-- name: ListCoursesDeletedBefore :many
-- Oldest first, the order purges go in.
SELECT id
FROM courses
WHERE deleted_at IS NOT NULL AND deleted_at < @before::timestamptz
ORDER BY deleted_at, id
LIMIT @page_limit;

-- name: LockDeletedCourse :one
SELECT id, category_id, code, id_number, title
FROM courses
WHERE id = @id AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: CourseIdentityTaken :one
-- Whether a live course other than id already holds the code or the ID number.
SELECT
    EXISTS (
        SELECT 1 FROM courses o
        WHERE o.deleted_at IS NULL AND o.id <> @id::uuid AND UPPER(o.code) = UPPER(@code::text)
    )::boolean AS code_taken,
    EXISTS (
        SELECT 1 FROM courses o
        WHERE o.deleted_at IS NULL AND o.id <> @id::uuid
          AND @id_number::text <> '' AND LOWER(o.id_number) = LOWER(@id_number::text)
    )::boolean AS id_number_taken;

-- name: RestoreCourse :execrows
UPDATE courses
SET deleted_at = NULL, updated_at = NOW()
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: PurgeCourse :execrows
-- Everything of the course goes with it, by ON DELETE CASCADE.
DELETE FROM courses
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListDeletedSections :many
SELECT s.id, s.course_id, s.title, s.deleted_at::timestamptz AS deleted_at,
       c.code AS course_code, c.title AS course_title,
       (c.deleted_at IS NULL)::boolean AS course_live
FROM course_sections s
JOIN courses c ON c.id = s.course_id
WHERE s.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR s.title ILIKE @search_pattern::text
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
  )
ORDER BY s.deleted_at DESC, s.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountDeletedSections :one
SELECT COUNT(*)
FROM course_sections s
JOIN courses c ON c.id = s.course_id
WHERE s.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR s.title ILIKE @search_pattern::text
      OR c.title ILIKE @search_pattern::text
      OR c.code ILIKE @search_pattern::text
  );

-- name: ListSectionsDeletedBefore :many
SELECT id
FROM course_sections
WHERE deleted_at IS NOT NULL AND deleted_at < @before::timestamptz
ORDER BY deleted_at, id
LIMIT @page_limit;

-- name: GetDeletedSectionCourseID :one
SELECT course_id
FROM course_sections
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: LockDeletedSection :one
SELECT id, course_id, title
FROM course_sections
WHERE id = @id AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: RestoreSection :execrows
-- Appends the section after the live ones. The caller holds LockCourse, so
-- positions cannot collide.
UPDATE course_sections
SET deleted_at = NULL,
    updated_at = NOW(),
    position = (
        SELECT COALESCE(MAX(s.position) + 1, 0) FROM course_sections s
        WHERE s.course_id = @course_id AND s.deleted_at IS NULL
    )
WHERE course_sections.id = @id AND course_sections.course_id = @course_id
  AND course_sections.deleted_at IS NOT NULL;

-- name: PurgeSection :execrows
-- The deleted activities still in the section go with it, by ON DELETE CASCADE.
DELETE FROM course_sections
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListDeletedCategories :many
-- in_use: subcategories or courses still point at the category, deleted ones
-- included, so it cannot be purged before them.
SELECT c.id, c.parent_id, c.name, c.slug, c.deleted_at::timestamptz AS deleted_at,
       p.name AS parent_name,
       (c.parent_id IS NULL OR p.deleted_at IS NULL)::boolean AS parent_live,
       EXISTS (
           SELECT 1 FROM categories o
           WHERE o.deleted_at IS NULL AND o.id <> c.id AND LOWER(o.slug) = LOWER(c.slug)
       )::boolean AS slug_taken,
       (
           EXISTS (SELECT 1 FROM categories k WHERE k.parent_id = c.id)
           OR EXISTS (SELECT 1 FROM courses k WHERE k.category_id = c.id)
       )::boolean AS in_use
FROM categories c
LEFT JOIN categories p ON p.id = c.parent_id
WHERE c.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR c.name ILIKE @search_pattern::text
      OR c.slug ILIKE @search_pattern::text
  )
ORDER BY c.deleted_at DESC, c.id DESC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountDeletedCategories :one
SELECT COUNT(*)
FROM categories c
WHERE c.deleted_at IS NOT NULL
  AND (
      @search_pattern::text = ''
      OR c.name ILIKE @search_pattern::text
      OR c.slug ILIKE @search_pattern::text
  );

-- name: ListCategoriesDeletedBefore :many
SELECT id
FROM categories
WHERE deleted_at IS NOT NULL AND deleted_at < @before::timestamptz
ORDER BY deleted_at, id
LIMIT @page_limit;

-- name: LockDeletedCategory :one
SELECT id, parent_id, name, slug
FROM categories
WHERE id = @id AND deleted_at IS NOT NULL
FOR UPDATE;

-- name: CategorySlugTaken :one
SELECT EXISTS (
    SELECT 1 FROM categories o
    WHERE o.deleted_at IS NULL AND o.id <> @id::uuid AND LOWER(o.slug) = LOWER(@slug::text)
)::boolean;

-- name: RestoreCategory :execrows
UPDATE categories
SET deleted_at = NULL, updated_at = NOW()
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: PurgeCategory :execrows
-- Fails with a foreign key violation while subcategories, courses or cohorts
-- still point at the category (ON DELETE RESTRICT).
DELETE FROM categories
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListSectionLabels :many
-- What the recycle bin shows of the section and course of deleted activities,
-- whether or not those are deleted themselves.
SELECT s.id, s.title, (s.deleted_at IS NULL)::boolean AS section_live,
       c.id AS course_id, c.code AS course_code, c.title AS course_title,
       (c.deleted_at IS NULL)::boolean AS course_live
FROM course_sections s
JOIN courses c ON c.id = s.course_id
WHERE s.id = ANY(@ids::uuid[]);

-- name: ListCourseImageFiles :many
-- The cover images of the courses, deleted ones included.
SELECT id, image_storage_key::text AS storage_key
FROM courses
WHERE id = ANY(@ids::uuid[]) AND image_storage_key IS NOT NULL;

-- name: ListCourseCreators :many
-- Which of user_ids created a course, deleted ones included: courses.created_by
-- keeps them from being purged (ON DELETE RESTRICT).
SELECT DISTINCT created_by
FROM courses
WHERE created_by = ANY(@user_ids::uuid[]);

-- Calendar & Notifications ----------------------------------------------------

-- name: ListCalendarCoursesForUser :many
-- Every live course the user created, holds direct course:edit on, or has an
-- active enrolment in (visible courses only for non-editing learners).
SELECT c.id, c.code, c.title, c.visible, c.created_by
FROM courses c
WHERE c.deleted_at IS NULL
  AND (
      c.created_by = @user_id
      OR c.id = ANY(@teaching_course_ids::uuid[])
      OR (
          c.visible = TRUE
          AND EXISTS (
              SELECT 1 FROM enrollments e
              WHERE e.course_id = c.id AND e.user_id = @user_id AND e.status = 'active'
          )
      )
  )
ORDER BY c.title ASC, c.id ASC;

-- name: ListVisibleSectionIDsByCourses :many
SELECT id, course_id
FROM course_sections
WHERE course_id = ANY(@course_ids::uuid[])
  AND deleted_at IS NULL
  AND is_visible = TRUE;

-- name: ListActiveCourseParticipantIDs :many
-- Active enrolled users (students + teaching staff) of a live course.
SELECT e.user_id
FROM enrollments e
JOIN courses c ON c.id = e.course_id AND c.deleted_at IS NULL
WHERE e.course_id = @course_id AND e.status = 'active'
ORDER BY e.created_at ASC, e.user_id ASC;

-- name: CountPublicCatalog :one
-- What a visitor finds in the catalog: public courses and visible categories.
SELECT (SELECT COUNT(*) FROM courses c
        WHERE c.deleted_at IS NULL AND c.status = 'published' AND c.visibility = 'public' AND c.visible = TRUE)::bigint AS courses,
       (SELECT COUNT(*) FROM categories g
        WHERE g.deleted_at IS NULL AND g.is_visible = TRUE)::bigint AS categories;
