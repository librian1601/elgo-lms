-- M6A-05: system and category cohorts, cohort memberships, course cohort syncs,
-- cohort RBAC capabilities, and cohort_sync tracking on enrollments.

-- +goose Up
INSERT INTO capabilities (id, key, description)
VALUES
    ('01900000-0000-7001-8000-000000000105', 'cohort:view', 'View cohorts and their membership lists.'),
    ('01900000-0000-7001-8000-000000000106', 'cohort:manage', 'Create, update, delete cohorts and manage cohort memberships.')
ON CONFLICT DO NOTHING;

-- system_admin receives both cohort capabilities; course_creator and teacher
-- receive cohort:view so they can browse cohorts when linking Cohort Sync.
INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
JOIN capabilities c ON c.key IN ('cohort:view', 'cohort:manage')
WHERE r.slug = 'system_admin'
ON CONFLICT (role_id, capability_id) DO NOTHING;

INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
JOIN capabilities c ON c.key = 'cohort:view'
WHERE r.slug IN ('course_creator', 'teacher')
ON CONFLICT (role_id, capability_id) DO NOTHING;

CREATE TABLE cohorts (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    id_number TEXT,
    description TEXT NOT NULL DEFAULT '',
    scope TEXT NOT NULL CHECK (scope IN ('system', 'category')),
    category_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
    visible BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_cohorts_scope_category CHECK (
        (scope = 'system' AND category_id IS NULL) OR
        (scope = 'category' AND category_id IS NOT NULL)
    )
);

CREATE UNIQUE INDEX uq_cohorts_id_number_active
    ON cohorts (LOWER(id_number))
    WHERE id_number IS NOT NULL AND deleted_at IS NULL;

CREATE INDEX idx_cohorts_scope_category_active
    ON cohorts (scope, category_id)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_cohorts_category_id
    ON cohorts (category_id)
    WHERE category_id IS NOT NULL;

CREATE INDEX idx_cohorts_created_by
    ON cohorts (created_by)
    WHERE created_by IS NOT NULL;

CREATE TABLE cohort_members (
    cohort_id UUID NOT NULL REFERENCES cohorts(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    added_by UUID REFERENCES users(id) ON DELETE SET NULL,
    added_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (cohort_id, user_id)
);

CREATE INDEX idx_cohort_members_user_id
    ON cohort_members (user_id);

CREATE INDEX idx_cohort_members_added_by
    ON cohort_members (added_by)
    WHERE added_by IS NOT NULL;

CREATE TABLE course_cohort_syncs (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    cohort_id UUID NOT NULL REFERENCES cohorts(id) ON DELETE CASCADE,
    role_slug TEXT NOT NULL DEFAULT 'student' CHECK (role_slug IN ('student', 'teacher')),
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_course_cohort_syncs_course_cohort UNIQUE (course_id, cohort_id)
);

CREATE INDEX idx_course_cohort_syncs_cohort_id
    ON course_cohort_syncs (cohort_id);

CREATE INDEX idx_course_cohort_syncs_created_by
    ON course_cohort_syncs (created_by)
    WHERE created_by IS NOT NULL;

-- Track which cohort sync created a cohort_sync enrolment so unlinking a sync,
-- deleting a cohort, or removing a member never touches manual/self enrolments.
-- Kept as a plain UUID (no FK cascade) so cohort can delete its sync row in its
-- own transaction and drive enrolment cleanup via post-commit events.
ALTER TABLE enrollments
    DROP CONSTRAINT enrollments_enrol_method_check,
    ADD COLUMN cohort_sync_id UUID,
    ADD CONSTRAINT enrollments_enrol_method_check
        CHECK (enrol_method IN ('manual', 'self_enrol_key', 'cohort_sync')),
    ADD CONSTRAINT chk_enrollments_cohort_sync CHECK (
        (enrol_method = 'cohort_sync' AND cohort_sync_id IS NOT NULL) OR
        (enrol_method <> 'cohort_sync' AND cohort_sync_id IS NULL)
    );

CREATE INDEX idx_enrollments_cohort_sync_id
    ON enrollments (cohort_sync_id)
    WHERE cohort_sync_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_enrollments_cohort_sync_id;

DELETE FROM enrollments WHERE enrol_method = 'cohort_sync';

ALTER TABLE enrollments
    DROP CONSTRAINT IF EXISTS chk_enrollments_cohort_sync,
    DROP CONSTRAINT IF EXISTS enrollments_enrol_method_check,
    DROP COLUMN IF EXISTS cohort_sync_id,
    ADD CONSTRAINT enrollments_enrol_method_check
        CHECK (enrol_method IN ('manual', 'self_enrol_key'));

DROP TABLE IF EXISTS course_cohort_syncs;
DROP TABLE IF EXISTS cohort_members;
DROP TABLE IF EXISTS cohorts;

DELETE FROM role_capabilities
WHERE capability_id IN (
    SELECT id FROM capabilities WHERE key IN ('cohort:view', 'cohort:manage')
);

DELETE FROM capabilities
WHERE key IN ('cohort:view', 'cohort:manage');
