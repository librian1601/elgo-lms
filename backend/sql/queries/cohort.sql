-- Queries owned by modules/cohort: cohorts, cohort_members, and
-- course_cohort_syncs. Must NEVER touch users or enrollments tables.

-- Cohorts ---------------------------------------------------------------------

-- name: GetCohort :one
SELECT c.id, c.name, c.id_number, c.description, c.scope, c.category_id, c.visible,
       c.created_by, c.created_at, c.updated_at,
       (SELECT COUNT(*) FROM cohort_members cm WHERE cm.cohort_id = c.id) AS member_count
FROM cohorts c
WHERE c.id = @id AND c.deleted_at IS NULL;

-- name: LockCohort :one
SELECT id, name, id_number, description, scope, category_id, visible,
       created_by, created_at, updated_at
FROM cohorts
WHERE id = @id AND deleted_at IS NULL
FOR NO KEY UPDATE;

-- name: ListCohortsByIDNumbers :many
SELECT id, name, id_number, scope, category_id, visible
FROM cohorts
WHERE deleted_at IS NULL
  AND id_number IS NOT NULL
  AND LOWER(id_number) = ANY(@id_numbers_lower::text[]);

-- name: ListCohorts :many
SELECT c.id, c.name, c.id_number, c.description, c.scope, c.category_id, c.visible,
       c.created_by, c.created_at, c.updated_at,
       (SELECT COUNT(*) FROM cohort_members cm WHERE cm.cohort_id = c.id) AS member_count
FROM cohorts c
WHERE c.deleted_at IS NULL
  AND (
      (@see_all_visible::boolean AND c.visible)
      OR @see_all_hidden::boolean
      OR (c.scope = 'system' AND ((c.visible AND @see_system_visible::boolean) OR @see_system_hidden::boolean))
      OR (c.scope = 'category' AND (
          (c.visible AND c.category_id = ANY(@visible_category_ids::uuid[]))
          OR c.category_id = ANY(@hidden_category_ids::uuid[])
      ))
  )
  AND (@scope::text = '' OR c.scope = @scope::text)
  AND (sqlc.narg('category_id')::uuid IS NULL OR c.category_id = sqlc.narg('category_id')::uuid)
  AND (
      @search_pattern::text = ''
      OR c.name ILIKE @search_pattern::text
      OR COALESCE(c.id_number, '') ILIKE @search_pattern::text
  )
ORDER BY c.name ASC, c.id ASC
LIMIT @page_limit OFFSET @page_offset;

-- name: CountCohorts :one
SELECT COUNT(*)
FROM cohorts c
WHERE c.deleted_at IS NULL
  AND (
      (@see_all_visible::boolean AND c.visible)
      OR @see_all_hidden::boolean
      OR (c.scope = 'system' AND ((c.visible AND @see_system_visible::boolean) OR @see_system_hidden::boolean))
      OR (c.scope = 'category' AND (
          (c.visible AND c.category_id = ANY(@visible_category_ids::uuid[]))
          OR c.category_id = ANY(@hidden_category_ids::uuid[])
      ))
  )
  AND (@scope::text = '' OR c.scope = @scope::text)
  AND (sqlc.narg('category_id')::uuid IS NULL OR c.category_id = sqlc.narg('category_id')::uuid)
  AND (
      @search_pattern::text = ''
      OR c.name ILIKE @search_pattern::text
      OR COALESCE(c.id_number, '') ILIKE @search_pattern::text
  );

-- name: CreateCohort :one
INSERT INTO cohorts (id, name, id_number, description, scope, category_id, visible, created_by)
VALUES (@id, @name, @id_number, @description, @scope, @category_id, @visible, @created_by)
RETURNING id, name, id_number, description, scope, category_id, visible, created_by, created_at, updated_at;

-- name: UpdateCohort :one
UPDATE cohorts
SET name = @name,
    id_number = @id_number,
    description = @description,
    scope = @scope,
    category_id = @category_id,
    visible = @visible,
    updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL
RETURNING id, name, id_number, description, scope, category_id, visible, created_by, created_at, updated_at;

-- name: SoftDeleteCohort :execrows
UPDATE cohorts
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = @id AND deleted_at IS NULL;

-- Members ---------------------------------------------------------------------

-- name: ListCohortMembers :many
SELECT cohort_id, user_id, added_by, added_at
FROM cohort_members
WHERE cohort_id = @cohort_id
ORDER BY added_at DESC, user_id DESC;

-- name: AddCohortMembers :many
INSERT INTO cohort_members (cohort_id, user_id, added_by)
SELECT @cohort_id, unnest(@user_ids::uuid[]), sqlc.narg('added_by')::uuid
ON CONFLICT (cohort_id, user_id) DO NOTHING
RETURNING user_id;

-- name: RemoveCohortMembers :many
DELETE FROM cohort_members
WHERE cohort_id = @cohort_id AND user_id = ANY(@user_ids::uuid[])
RETURNING user_id;

-- Course Cohort Syncs ---------------------------------------------------------

-- name: ListCourseCohortSyncs :many
SELECT s.id, s.course_id, s.cohort_id, s.role_slug, s.created_by, s.created_at,
       c.name AS cohort_name, c.id_number AS cohort_id_number, c.scope AS cohort_scope,
       c.category_id AS cohort_category_id, c.visible AS cohort_visible,
       (SELECT COUNT(*) FROM cohort_members cm WHERE cm.cohort_id = c.id) AS member_count
FROM course_cohort_syncs s
JOIN cohorts c ON c.id = s.cohort_id AND c.deleted_at IS NULL
WHERE s.course_id = @course_id
ORDER BY s.created_at ASC, s.id ASC;

-- name: GetCourseCohortSync :one
SELECT s.id, s.course_id, s.cohort_id, s.role_slug, s.created_by, s.created_at,
       c.name AS cohort_name, c.id_number AS cohort_id_number, c.scope AS cohort_scope,
       c.category_id AS cohort_category_id, c.visible AS cohort_visible,
       (SELECT COUNT(*) FROM cohort_members cm WHERE cm.cohort_id = c.id) AS member_count
FROM course_cohort_syncs s
JOIN cohorts c ON c.id = s.cohort_id AND c.deleted_at IS NULL
WHERE s.id = @id AND s.course_id = @course_id;

-- name: ListSyncsByCohort :many
SELECT id, course_id, cohort_id, role_slug, created_by, created_at
FROM course_cohort_syncs
WHERE cohort_id = @cohort_id
ORDER BY created_at ASC, id ASC;

-- name: CreateCourseCohortSync :one
INSERT INTO course_cohort_syncs (id, course_id, cohort_id, role_slug, created_by)
VALUES (@id, @course_id, @cohort_id, @role_slug, @created_by)
RETURNING id, course_id, cohort_id, role_slug, created_by, created_at;

-- name: DeleteCourseCohortSync :execrows
DELETE FROM course_cohort_syncs
WHERE id = @id AND course_id = @course_id;

-- name: DeleteSyncsByCohort :many
DELETE FROM course_cohort_syncs
WHERE cohort_id = @cohort_id
RETURNING id, course_id, cohort_id, role_slug, created_by, created_at;

-- name: ListAlternativeCourseSyncs :many
-- Finds another active cohort sync on the same course covering each user, so
-- removing one overlapping cohort reassigns the sync instead of unenrolling.
SELECT DISTINCT ON (cm.user_id)
    cm.user_id,
    s.id AS sync_id,
    s.role_slug
FROM course_cohort_syncs s
JOIN cohorts c ON c.id = s.cohort_id AND c.deleted_at IS NULL
JOIN cohort_members cm ON cm.cohort_id = s.cohort_id
WHERE s.course_id = @course_id
  AND s.id <> @exclude_sync_id
  AND cm.user_id = ANY(@user_ids::uuid[])
ORDER BY cm.user_id,
         CASE WHEN s.role_slug = 'teacher' THEN 0 ELSE 1 END,
         s.created_at ASC, s.id ASC;
