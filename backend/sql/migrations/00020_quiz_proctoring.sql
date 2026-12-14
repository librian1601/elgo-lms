-- M6C-04: Live Exam Proctoring Dashboard — seed `quiz:proctor` RBAC capability
-- (granted to system_admin and teacher) and create audit table
-- `quiz_proctor_actions` for force-submit and time-extension actions.

-- +goose Up
INSERT INTO capabilities (id, key, description)
VALUES (
    '01900000-0000-7001-8000-000000000404',
    'quiz:proctor',
    'Monitor live exam attempts, force-submit active attempts, and extend attempt deadlines.'
)
ON CONFLICT DO NOTHING;

INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
JOIN capabilities c ON c.key = 'quiz:proctor'
WHERE r.slug IN ('system_admin', 'teacher')
ON CONFLICT (role_id, capability_id) DO NOTHING;

CREATE TABLE quiz_proctor_actions (
    id UUID PRIMARY KEY,
    quiz_id UUID NOT NULL REFERENCES quizzes(activity_id) ON DELETE CASCADE,
    attempt_id UUID NOT NULL REFERENCES quiz_attempts(id) ON DELETE CASCADE,
    actor_id UUID NOT NULL,
    action TEXT NOT NULL CHECK (action IN ('force_submit', 'extend_time')),
    reason TEXT NOT NULL DEFAULT '',
    delta_seconds INT NOT NULL DEFAULT 0 CHECK (delta_seconds >= 0),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_quiz_proctor_actions_quiz_created
    ON quiz_proctor_actions (quiz_id, created_at DESC);

CREATE INDEX idx_quiz_proctor_actions_attempt_created
    ON quiz_proctor_actions (attempt_id, created_at DESC);

CREATE INDEX idx_quiz_proctor_actions_actor
    ON quiz_proctor_actions (actor_id);

-- +goose Down
DROP TABLE IF EXISTS quiz_proctor_actions;

DELETE FROM role_capabilities
WHERE capability_id IN (
    SELECT id FROM capabilities WHERE key = 'quiz:proctor'
);

DELETE FROM capabilities
WHERE key = 'quiz:proctor';
