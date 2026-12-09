-- +goose Up
-- Weighted groups of grade items in a course. The weights of the categories are
-- relative to one another: they need not add up to 100.
CREATE TABLE grade_categories (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    weight NUMERIC(5,2) NOT NULL DEFAULT 0.00 CHECK (weight >= 0 AND weight <= 100),
    sort_order INT NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- The target of the composite foreign key of grade_items.
    CONSTRAINT uq_grade_categories_id_course UNIQUE (id, course_id)
);

CREATE INDEX idx_grade_categories_course_sort
    ON grade_categories (course_id, sort_order);

-- Everything that is graded in a course: an assignment or a quiz, filled in by
-- their events, or a manual item that teachers grade in the gradebook itself.
-- source_id names the activity and is deliberately not a foreign key: the
-- activity belongs to another module, which reports its removal with an event.
CREATE TABLE grade_items (
    id UUID PRIMARY KEY,
    course_id UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    category_id UUID,
    source_type TEXT NOT NULL CHECK (source_type IN ('assignment', 'quiz', 'manual')),
    source_id UUID,
    title TEXT NOT NULL,
    max_score NUMERIC(6,2) NOT NULL DEFAULT 100.00 CHECK (max_score > 0),
    -- Relative to the other items of its category, or of the course when the
    -- course has no weighted categories.
    weight NUMERIC(5,2) NOT NULL DEFAULT 1.00 CHECK (weight >= 0),
    is_hidden BOOLEAN NOT NULL DEFAULT FALSE,
    position INT NOT NULL DEFAULT 0,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_grade_items_source CHECK ((source_type = 'manual') = (source_id IS NULL)),
    -- The category must be one of the same course. Removing it only clears
    -- category_id (PostgreSQL 15+), never course_id.
    CONSTRAINT fk_grade_items_category FOREIGN KEY (category_id, course_id)
        REFERENCES grade_categories (id, course_id) ON DELETE SET NULL (category_id)
);

CREATE UNIQUE INDEX uq_grade_items_source
    ON grade_items (source_type, source_id)
    WHERE source_id IS NOT NULL;

CREATE INDEX idx_grade_items_course_position
    ON grade_items (course_id, position);

CREATE INDEX idx_grade_items_category
    ON grade_items (category_id)
    WHERE category_id IS NOT NULL;

-- The grade of one user for one item. raw_score comes from the source's events;
-- override_score, set by a teacher, takes precedence over it and is never
-- touched by an event.
CREATE TABLE grade_entries (
    id UUID PRIMARY KEY,
    grade_item_id UUID NOT NULL REFERENCES grade_items(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    raw_score NUMERIC(6,2) CHECK (raw_score IS NULL OR raw_score >= 0),
    override_score NUMERIC(6,2) CHECK (override_score IS NULL OR override_score >= 0),
    feedback TEXT NOT NULL DEFAULT '',
    -- The newest graded_at among the source records behind raw_score.
    source_graded_at TIMESTAMPTZ,
    overridden_by UUID REFERENCES users(id) ON DELETE SET NULL,
    overridden_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_grade_entries_item_user UNIQUE (grade_item_id, user_id),
    -- overridden_by is left out: removing the teacher keeps the override.
    CONSTRAINT chk_grade_entries_override CHECK ((override_score IS NULL) = (overridden_at IS NULL))
);

CREATE INDEX idx_grade_entries_user
    ON grade_entries (user_id);

CREATE INDEX idx_grade_entries_overridden_by
    ON grade_entries (overridden_by)
    WHERE overridden_by IS NOT NULL;

-- The graded records behind raw_score: one row per assignment submission or
-- quiz attempt, each with its own latest grade. An older, late event changes
-- nothing, and a regraded attempt changes only its own row; raw_score is then
-- derived again from the rows of the entry (the highest percentage).
CREATE TABLE grade_entry_sources (
    id UUID PRIMARY KEY,
    grade_item_id UUID NOT NULL REFERENCES grade_items(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    -- The submission or attempt; owned by its module, so not a foreign key.
    source_record_id UUID NOT NULL,
    -- On the scale of max_score, the source's own when it was graded.
    score NUMERIC(6,2) NOT NULL CHECK (score >= 0),
    max_score NUMERIC(6,2) NOT NULL CHECK (max_score > 0),
    graded_at TIMESTAMPTZ NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_grade_entry_sources_record UNIQUE (grade_item_id, source_record_id)
);

CREATE INDEX idx_grade_entry_sources_entry
    ON grade_entry_sources (grade_item_id, user_id);

CREATE INDEX idx_grade_entry_sources_user
    ON grade_entry_sources (user_id);

-- +goose Down
DROP TABLE IF EXISTS grade_entry_sources;
DROP TABLE IF EXISTS grade_entries;
DROP TABLE IF EXISTS grade_items;
DROP TABLE IF EXISTS grade_categories;
