-- +goose Up
CREATE TABLE categories (
    id UUID PRIMARY KEY,
    parent_id UUID REFERENCES categories(id) ON DELETE RESTRICT,
    name TEXT NOT NULL,
    slug TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    sort_order INT NOT NULL DEFAULT 0,
    is_visible BOOLEAN NOT NULL DEFAULT TRUE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_categories_no_self_parent CHECK (parent_id IS NULL OR parent_id <> id)
);

CREATE UNIQUE INDEX uq_categories_slug_active
    ON categories (LOWER(slug))
    WHERE deleted_at IS NULL;

CREATE INDEX idx_categories_parent_sort_active
    ON categories (parent_id, sort_order)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_categories_parent_id
    ON categories (parent_id)
    WHERE parent_id IS NOT NULL;

CREATE TABLE courses (
    id UUID PRIMARY KEY,
    category_id UUID NOT NULL REFERENCES categories(id) ON DELETE RESTRICT,
    code TEXT NOT NULL,
    title TEXT NOT NULL,
    short_name TEXT NOT NULL DEFAULT '',
    summary TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'archived')),
    visibility TEXT NOT NULL DEFAULT 'public' CHECK (visibility IN ('public', 'private')),
    self_enrol_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    enrollment_key TEXT,
    max_students INT CHECK (max_students IS NULL OR max_students > 0),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE UNIQUE INDEX uq_courses_code_active
    ON courses (UPPER(code))
    WHERE deleted_at IS NULL;

CREATE INDEX idx_courses_catalog_active
    ON courses (status, visibility, category_id)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_courses_category_id
    ON courses (category_id);

CREATE INDEX idx_courses_created_by
    ON courses (created_by);

CREATE TABLE course_sections (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    title TEXT NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    position INT NOT NULL DEFAULT 0 CHECK (position >= 0),
    is_visible BOOLEAN NOT NULL DEFAULT TRUE,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_course_sections_course_position
    ON course_sections (course_id, position);

CREATE TABLE enrollments (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_slug TEXT NOT NULL DEFAULT 'student',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended', 'completed')),
    enrol_method TEXT NOT NULL CHECK (enrol_method IN ('manual', 'self_enrol_key')),
    enrolled_by UUID REFERENCES users(id) ON DELETE SET NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_enrollments_course_user UNIQUE (course_id, user_id)
);

CREATE INDEX idx_enrollments_user_status
    ON enrollments (user_id, status);

CREATE INDEX idx_enrollments_course_status
    ON enrollments (course_id, status);

CREATE INDEX idx_enrollments_enrolled_by
    ON enrollments (enrolled_by)
    WHERE enrolled_by IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS enrollments;
DROP TABLE IF EXISTS course_sections;
DROP TABLE IF EXISTS courses;
DROP TABLE IF EXISTS categories;
