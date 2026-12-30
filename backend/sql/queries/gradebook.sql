-- Queries owned by modules/gradebook: grade_categories, grade_items,
-- grade_entries and grade_entry_sources. Courses, enrolments and users are
-- asked for through the module's interfaces, never joined here.
--
-- Lock order inside a transaction: grade item row (FOR SHARE, or FOR UPDATE to
-- change it), then entry slot (advisory), then entry source rows, then entry
-- rows.

-- Categories ------------------------------------------------------------------

-- name: ListGradeCategories :many
SELECT id, course_id, name, weight, sort_order, created_at, updated_at
FROM grade_categories
WHERE course_id = @course_id
ORDER BY sort_order, created_at, id;

-- name: GetGradeCategory :one
SELECT id, course_id, name, weight, sort_order, created_at, updated_at
FROM grade_categories
WHERE id = @id;

-- name: CreateGradeCategory :one
INSERT INTO grade_categories (id, course_id, name, weight, sort_order)
VALUES (@id, @course_id, @name, @weight, @sort_order)
RETURNING id, course_id, name, weight, sort_order, created_at, updated_at;

-- name: UpdateGradeCategory :one
UPDATE grade_categories
SET name = @name, weight = @weight, sort_order = @sort_order, updated_at = NOW()
WHERE id = @id
RETURNING id, course_id, name, weight, sort_order, created_at, updated_at;

-- name: DeleteGradeCategory :execrows
-- Its items stay, without a category.
DELETE FROM grade_categories
WHERE id = @id;

-- Items -----------------------------------------------------------------------

-- name: ListGradeItems :many
SELECT id, course_id, category_id, source_type, source_id, title, max_score, weight,
       is_hidden, position, created_at, updated_at
FROM grade_items
WHERE course_id = @course_id
ORDER BY position, created_at, id;

-- name: GetGradeItem :one
SELECT id, course_id, category_id, source_type, source_id, title, max_score, weight,
       is_hidden, position, created_at, updated_at
FROM grade_items
WHERE id = @id;

-- name: LockGradeItemForShare :one
-- Keeps max_score still while a score on its scale is written.
SELECT id, course_id, category_id, source_type, source_id, title, max_score, weight,
       is_hidden, position, created_at, updated_at
FROM grade_items
WHERE id = @id
FOR SHARE;

-- name: LockGradeItemForUpdate :one
SELECT id, course_id, category_id, source_type, source_id, title, max_score, weight,
       is_hidden, position, created_at, updated_at
FROM grade_items
WHERE id = @id
FOR UPDATE;

-- name: FindSourceGradeItem :one
SELECT id, course_id, category_id, source_type, source_id, title, max_score, weight,
       is_hidden, position, created_at, updated_at
FROM grade_items
WHERE source_type = @source_type AND source_id = @source_id;

-- name: CreateSourceGradeItem :one
-- Returns no row when the source already has an item: concurrent events of one
-- activity create it once.
INSERT INTO grade_items (id, course_id, source_type, source_id, title, max_score, position)
VALUES (
    @id, @course_id, @source_type, @source_id, @title, @max_score,
    (SELECT COALESCE(MAX(g.position) + 1, 0) FROM grade_items g WHERE g.course_id = @course_id)
)
ON CONFLICT (source_type, source_id) WHERE source_id IS NOT NULL DO NOTHING
RETURNING id, course_id, category_id, source_type, source_id, title, max_score, weight,
          is_hidden, position, created_at, updated_at;

-- name: CreateManualGradeItem :one
-- A nil position appends the item.
INSERT INTO grade_items (
    id, course_id, category_id, source_type, title, max_score, weight, is_hidden, position
)
VALUES (
    @id, @course_id, @category_id, 'manual', @title, @max_score, @weight, @is_hidden,
    COALESCE(
        sqlc.narg('position')::int,
        (SELECT COALESCE(MAX(g.position) + 1, 0) FROM grade_items g WHERE g.course_id = @course_id)
    )
)
RETURNING id, course_id, category_id, source_type, source_id, title, max_score, weight,
          is_hidden, position, created_at, updated_at;

-- name: UpdateGradeItem :one
UPDATE grade_items
SET category_id = @category_id, title = @title, max_score = @max_score, weight = @weight,
    is_hidden = @is_hidden, position = @position, updated_at = NOW()
WHERE id = @id
RETURNING id, course_id, category_id, source_type, source_id, title, max_score, weight,
          is_hidden, position, created_at, updated_at;

-- name: RenameSourceGradeItem :exec
-- Follows the title of the activity. Locks the row only when it changes.
UPDATE grade_items
SET title = @title, updated_at = NOW()
WHERE id = @id AND title <> @title;

-- name: DeleteGradeItem :execrows
DELETE FROM grade_items
WHERE id = @id;

-- name: DeleteSourceGradeItems :execrows
DELETE FROM grade_items
WHERE source_type = @source_type AND source_id = @source_id;

-- name: RescaleGradeEntries :exec
-- Keeps the percentages of the item's scores when its max_score changes. Call
-- it under LockGradeItemForUpdate.
-- CAST(...) rather than ::numeric: sqlc mangles `@a::numeric / @b::numeric`.
UPDATE grade_entries
SET raw_score = ROUND(raw_score * CAST(@new_max_score AS numeric) / CAST(@old_max_score AS numeric), 2),
    override_score = ROUND(override_score * CAST(@new_max_score AS numeric) / CAST(@old_max_score AS numeric), 2),
    updated_at = NOW()
WHERE grade_item_id = @grade_item_id
  AND (raw_score IS NOT NULL OR override_score IS NOT NULL);

-- name: RefreshItemRawScores :exec
-- RefreshGradeEntryRawScore for every entry of an item. Call it under
-- LockGradeItemForUpdate, which keeps the source records still.
UPDATE grade_entries e
SET raw_score = ROUND(best.share * CAST(@item_max_score AS numeric), 2), updated_at = NOW()
FROM (
    SELECT s.user_id, MAX(LEAST(s.score / s.max_score, 1)) AS share
    FROM grade_entry_sources s
    WHERE s.grade_item_id = @grade_item_id
    GROUP BY s.user_id
) best
WHERE e.grade_item_id = @grade_item_id AND e.user_id = best.user_id;

-- Entries ---------------------------------------------------------------------

-- name: LockGradeEntrySlot :exec
-- Serializes the source records of one user for one item, including the first,
-- when there is no row to lock yet.
SELECT pg_advisory_xact_lock(hashtextextended(@lock_name::text, 0));

-- name: GetLatestGradeEntrySourceTime :one
-- Returns the newest graded_at among a user's stored source records for one
-- item so replaced aggregate grades can reject stale out-of-order events.
SELECT graded_at
FROM grade_entry_sources
WHERE grade_item_id = @grade_item_id AND user_id = @user_id
ORDER BY graded_at DESC
LIMIT 1;

-- name: DeleteUserGradeEntrySources :exec
-- Clears a user's prior per-attempt source records for an item before storing
-- an authoritative aggregated grade (e.g. quiz grading_method).
DELETE FROM grade_entry_sources
WHERE grade_item_id = @grade_item_id AND user_id = @user_id;

-- name: ClearGradeEntryRawScore :exec
-- Clears the derived raw score of a user's grade entry when all source records
-- (such as quiz attempts) have been removed, leaving any manual override intact.
UPDATE grade_entries
SET raw_score = NULL,
    source_graded_at = NULL,
    updated_at = NOW()
WHERE grade_item_id = @grade_item_id AND user_id = @user_id;

-- name: DeleteEmptyGradeEntry :exec
-- Removes a grade entry once neither a derived raw score nor a teacher
-- override/feedback remains.
DELETE FROM grade_entries
WHERE grade_item_id = @grade_item_id
  AND user_id = @user_id
  AND raw_score IS NULL
  AND override_score IS NULL
  AND feedback = '';

-- name: UpsertGradeEntrySource :one
-- Records a grade unless the stored grade of the record is newer: delivery is
-- asynchronous and unordered. Returns no row for an outdated grade.
INSERT INTO grade_entry_sources (
    id, grade_item_id, user_id, source_record_id, score, max_score, graded_at
)
VALUES (@id, @grade_item_id, @user_id, @source_record_id, @score, @max_score, @graded_at)
ON CONFLICT (grade_item_id, source_record_id) DO UPDATE
SET score = EXCLUDED.score, max_score = EXCLUDED.max_score, graded_at = EXCLUDED.graded_at,
    updated_at = NOW()
WHERE grade_entry_sources.graded_at <= EXCLUDED.graded_at
RETURNING id, grade_item_id, user_id, source_record_id, score, max_score, graded_at;

-- name: RefreshGradeEntryRawScore :one
-- Derives raw_score from the entry's source records: their highest percentage,
-- on the scale of the item. Leaves the override and the feedback alone. Call it
-- under LockGradeEntrySlot, after a record was written.
INSERT INTO grade_entries (id, grade_item_id, user_id, raw_score, source_graded_at)
SELECT @id, @grade_item_id, @user_id,
       ROUND(MAX(LEAST(s.score / s.max_score, 1)) * @item_max_score::numeric, 2),
       MAX(s.graded_at)
FROM grade_entry_sources s
WHERE s.grade_item_id = @grade_item_id AND s.user_id = @user_id
ON CONFLICT (grade_item_id, user_id) DO UPDATE
SET raw_score = EXCLUDED.raw_score, source_graded_at = EXCLUDED.source_graded_at,
    updated_at = NOW()
RETURNING id, grade_item_id, user_id, raw_score, override_score, feedback, source_graded_at,
          overridden_by, overridden_at, created_at, updated_at;

-- name: GetGradeEntry :one
SELECT id, grade_item_id, user_id, raw_score, override_score, feedback, source_graded_at,
       overridden_by, overridden_at, created_at, updated_at
FROM grade_entries
WHERE grade_item_id = @grade_item_id AND user_id = @user_id;

-- name: SetGradeEntryOverride :one
-- Sets or clears the teacher's override and feedback. Leaves raw_score alone.
INSERT INTO grade_entries (
    id, grade_item_id, user_id, override_score, feedback, overridden_by, overridden_at
)
VALUES (@id, @grade_item_id, @user_id, @override_score, @feedback, @overridden_by, @overridden_at)
ON CONFLICT (grade_item_id, user_id) DO UPDATE
SET override_score = EXCLUDED.override_score, feedback = EXCLUDED.feedback,
    overridden_by = EXCLUDED.overridden_by, overridden_at = EXCLUDED.overridden_at,
    updated_at = NOW()
RETURNING id, grade_item_id, user_id, raw_score, override_score, feedback, source_graded_at,
          overridden_by, overridden_at, created_at, updated_at;

-- name: ListCourseGradeEntries :many
SELECT e.id, e.grade_item_id, e.user_id, e.raw_score, e.override_score, e.feedback,
       e.source_graded_at, e.overridden_by, e.overridden_at, e.created_at, e.updated_at
FROM grade_entries e
JOIN grade_items i ON i.id = e.grade_item_id
WHERE i.course_id = @course_id;

-- name: ListUserGradeEntries :many
SELECT e.id, e.grade_item_id, e.user_id, e.raw_score, e.override_score, e.feedback,
       e.source_graded_at, e.overridden_by, e.overridden_at, e.created_at, e.updated_at
FROM grade_entries e
JOIN grade_items i ON i.id = e.grade_item_id
WHERE i.course_id = @course_id AND e.user_id = @user_id;
