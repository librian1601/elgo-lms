-- Soft-deleted course sections, and account names that a deleted account no
-- longer holds.
--
-- course_sections gains deleted_at. Deleting a section used to remove its row,
-- and the cascade to activities took the deleted activities with it, so a
-- section whose deleted activities still had quiz attempts, submissions or
-- grades could never be deleted. A soft-deleted section keeps its row, its
-- deleted activities and the student work under them.
--
-- users.username and the lower-cased email were unique among every account,
-- deleted ones included, so a deleted account kept its username and email for
-- good. They are now unique among accounts that are not deleted, without regard
-- to case, as modules/iam compares them.
--
-- Every other table with deleted_at already has partial unique indexes
-- (categories, courses, cohorts, course_groups, question_categories) or none
-- that a re-created row could collide with: storage keys stay globally unique.

-- +goose Up
ALTER TABLE course_sections
    ADD COLUMN deleted_at TIMESTAMPTZ;

-- Orders the live sections of a course; positions are only kept gapless among
-- them, so a deleted section may share a position with a live one.
DROP INDEX IF EXISTS idx_course_sections_course_position;
CREATE INDEX idx_course_sections_course_position_active
    ON course_sections (course_id, position)
    WHERE deleted_at IS NULL;

-- The cascade from courses also has to find soft deleted rows.
CREATE INDEX idx_course_sections_course_id
    ON course_sections (course_id);

ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_username_key;
DROP INDEX IF EXISTS uq_users_email_lower;

CREATE UNIQUE INDEX uq_users_username_active
    ON users (LOWER(username))
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX uq_users_email_lower_active
    ON users (LOWER(email))
    WHERE deleted_at IS NULL;

-- +goose Down
-- A deleted account whose username or email was taken again by a later
-- account would break the restored global constraints: it gets a tombstone
-- value built from its id instead. Deleted accounts cannot sign in, so nothing
-- that uses them changes.
UPDATE users AS u
SET username = u.username || '.deleted.' || u.id::text,
    updated_at = NOW()
WHERE u.deleted_at IS NOT NULL
  AND EXISTS (
      SELECT 1 FROM users AS other
      WHERE other.id <> u.id AND LOWER(other.username) = LOWER(u.username)
  );

UPDATE users AS u
SET email = u.email || '.deleted.' || u.id::text,
    updated_at = NOW()
WHERE u.deleted_at IS NOT NULL
  AND EXISTS (
      SELECT 1 FROM users AS other
      WHERE other.id <> u.id AND LOWER(other.email) = LOWER(u.email)
  );

DROP INDEX IF EXISTS uq_users_email_lower_active;
DROP INDEX IF EXISTS uq_users_username_active;

CREATE UNIQUE INDEX uq_users_email_lower ON users (LOWER(email));
ALTER TABLE users
    ADD CONSTRAINT users_username_key UNIQUE (username);

-- Without deleted_at every section is live again. A deleted section that holds
-- no activity at all is removed, as deleting it did before. One that still
-- holds deleted activities is kept, so that no quiz attempt, submission or
-- grade is lost, but hidden from students and moved after the live sections.
DELETE FROM course_sections AS s
WHERE s.deleted_at IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM activities AS a WHERE a.section_id = s.id);

WITH live AS (
    SELECT course_id, MAX(position) + 1 AS next_position
    FROM course_sections
    WHERE deleted_at IS NULL
    GROUP BY course_id
), restored AS (
    SELECT s.id,
           COALESCE(live.next_position, 0)
               + ROW_NUMBER() OVER (PARTITION BY s.course_id ORDER BY s.deleted_at, s.id) - 1 AS position
    FROM course_sections AS s
    LEFT JOIN live ON live.course_id = s.course_id
    WHERE s.deleted_at IS NOT NULL
)
UPDATE course_sections AS s
SET position = restored.position,
    is_visible = FALSE,
    updated_at = NOW()
FROM restored
WHERE restored.id = s.id;

DROP INDEX IF EXISTS idx_course_sections_course_id;
DROP INDEX IF EXISTS idx_course_sections_course_position_active;
ALTER TABLE course_sections
    DROP COLUMN IF EXISTS deleted_at;
CREATE INDEX idx_course_sections_course_position
    ON course_sections (course_id, position);
