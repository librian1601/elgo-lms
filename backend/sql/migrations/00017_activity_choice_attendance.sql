-- M6B-04 Slice 2: Choice (activity_choices, choice_options, choice_responses)
-- and Attendance (attendance_sessions, attendance_records).
--
-- user_id and marked_by hold iam user ids without a foreign key: the choice and
-- attendance modules resolve people through iam, and users are only soft deleted.

-- +goose Up
ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book', 'forum', 'choice', 'attendance'));

CREATE TABLE activity_choices (
    activity_id UUID PRIMARY KEY REFERENCES activities(id) ON DELETE CASCADE,
    allow_update BOOLEAN NOT NULL DEFAULT TRUE,
    allow_multiple BOOLEAN NOT NULL DEFAULT FALSE,
    show_results TEXT NOT NULL DEFAULT 'after_answer'
        CHECK (show_results IN ('never', 'after_answer', 'after_close', 'always')),
    show_names BOOLEAN NOT NULL DEFAULT FALSE,
    open_at TIMESTAMPTZ,
    close_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_activity_choices_window CHECK (close_at IS NULL OR open_at IS NULL OR close_at > open_at)
);

CREATE TABLE choice_options (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activity_choices(activity_id) ON DELETE CASCADE,
    label TEXT NOT NULL CHECK (char_length(btrim(label)) > 0),
    max_answers INT CHECK (max_answers IS NULL OR max_answers > 0),
    position INT NOT NULL CHECK (position >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (activity_id, id)
);

CREATE INDEX idx_choice_options_activity_pos
    ON choice_options (activity_id, position, id);

CREATE TABLE choice_responses (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activity_choices(activity_id) ON DELETE CASCADE,
    option_id UUID NOT NULL REFERENCES choice_options(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (activity_id, option_id, user_id),
    FOREIGN KEY (activity_id, option_id) REFERENCES choice_options (activity_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_choice_responses_activity_user
    ON choice_responses (activity_id, user_id);

CREATE INDEX idx_choice_responses_option
    ON choice_responses (option_id);

CREATE TABLE attendance_sessions (
    id UUID PRIMARY KEY,
    activity_id UUID NOT NULL REFERENCES activities(id) ON DELETE CASCADE,
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    allow_self_mark BOOLEAN NOT NULL DEFAULT FALSE,
    self_mark_code TEXT,
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_attendance_sessions_window CHECK (ends_at > starts_at),
    CONSTRAINT chk_attendance_sessions_code CHECK (self_mark_code IS NULL OR char_length(btrim(self_mark_code)) > 0)
);

CREATE INDEX idx_attendance_sessions_activity_active
    ON attendance_sessions (activity_id, starts_at, id)
    WHERE deleted_at IS NULL;

-- The cascade from activities also has to find soft deleted rows.
CREATE INDEX idx_attendance_sessions_activity_all
    ON attendance_sessions (activity_id);

CREATE TABLE attendance_records (
    id UUID PRIMARY KEY,
    session_id UUID NOT NULL REFERENCES attendance_sessions(id) ON DELETE CASCADE,
    user_id UUID NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('present', 'late', 'excused', 'absent')),
    remarks TEXT NOT NULL DEFAULT '',
    marked_by UUID NOT NULL,
    marked_at TIMESTAMPTZ NOT NULL,
    self_marked BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (session_id, user_id)
);

CREATE INDEX idx_attendance_records_session
    ON attendance_records (session_id);

CREATE INDEX idx_attendance_records_user_session
    ON attendance_records (user_id, session_id);

-- +goose Down
DROP TABLE IF EXISTS attendance_records;
DROP TABLE IF EXISTS attendance_sessions;
DROP TABLE IF EXISTS choice_responses;
DROP TABLE IF EXISTS choice_options;
DROP TABLE IF EXISTS activity_choices;

DELETE FROM activities
WHERE kind IN ('choice', 'attendance');

ALTER TABLE activities
    DROP CONSTRAINT IF EXISTS activities_kind_check,
    ADD CONSTRAINT activities_kind_check
        CHECK (kind IN ('resource', 'page', 'assignment', 'quiz', 'text_media', 'folder', 'book', 'forum'));
