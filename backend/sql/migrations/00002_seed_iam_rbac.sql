-- +goose Up
INSERT INTO roles (id, slug, name, description, is_system)
VALUES
    (
        '01900000-0000-7000-8000-000000000001',
        'system_admin',
        'System Administrator',
        'Full platform administration access across all contexts.',
        TRUE
    ),
    (
        '01900000-0000-7000-8000-000000000002',
        'course_creator',
        'Course Creator',
        'Create and manage courses within assigned categories or system scope.',
        TRUE
    ),
    (
        '01900000-0000-7000-8000-000000000003',
        'teacher',
        'Teacher',
        'Manage course content, enrollments, activities, quizzes, and grades.',
        TRUE
    ),
    (
        '01900000-0000-7000-8000-000000000004',
        'student',
        'Student',
        'Participate in courses, submit assignments, attempt quizzes, and view own grades.',
        TRUE
    )
ON CONFLICT DO NOTHING;

INSERT INTO capabilities (id, key, description)
VALUES
    -- System & IAM
    ('01900000-0000-7001-8000-000000000101', 'system:manage', 'Manage platform-wide settings, themes, and system configuration.'),
    ('01900000-0000-7001-8000-000000000102', 'user:read', 'View user profiles and directory listings.'),
    ('01900000-0000-7001-8000-000000000103', 'user:manage', 'Create, update, deactivate, and delete user accounts.'),
    ('01900000-0000-7001-8000-000000000104', 'role:assign', 'Assign and revoke roles for users across contexts.'),

    -- Category & Course
    ('01900000-0000-7001-8000-000000000201', 'category:read', 'Browse and view course categories.'),
    ('01900000-0000-7001-8000-000000000202', 'category:manage', 'Create, update, reorder, and delete course categories.'),
    ('01900000-0000-7001-8000-000000000203', 'course:read', 'View course details, sections, and syllabus.'),
    ('01900000-0000-7001-8000-000000000204', 'course:create', 'Create new courses within permitted categories.'),
    ('01900000-0000-7001-8000-000000000205', 'course:edit', 'Edit course settings, sections, and publication state.'),
    ('01900000-0000-7001-8000-000000000206', 'course:delete', 'Delete or permanently remove courses.'),
    ('01900000-0000-7001-8000-000000000207', 'course:enroll_manage', 'Enroll, unenroll, and manage course participants and enrollment keys.'),

    -- Activities & Assignments
    ('01900000-0000-7001-8000-000000000301', 'activity:read', 'View and access learning activities and resources.'),
    ('01900000-0000-7001-8000-000000000302', 'activity:manage', 'Create, edit, reorder, and delete course activities and assignments.'),
    ('01900000-0000-7001-8000-000000000303', 'assignment:submit', 'Submit work to course assignments.'),
    ('01900000-0000-7001-8000-000000000304', 'assignment:grade', 'Review, grade, and provide feedback on assignment submissions.'),

    -- Quiz
    ('01900000-0000-7001-8000-000000000401', 'quiz:manage', 'Create, edit, and configure question banks and quizzes.'),
    ('01900000-0000-7001-8000-000000000402', 'quiz:attempt', 'Start, save answers, and submit quiz attempts.'),
    ('01900000-0000-7001-8000-000000000403', 'quiz:grade', 'Review quiz attempts and manually grade subjective responses.'),

    -- Gradebook
    ('01900000-0000-7001-8000-000000000501', 'gradebook:view_own', 'View own grades and feedback in the course gradebook.'),
    ('01900000-0000-7001-8000-000000000502', 'gradebook:view_all', 'View and export gradebook entries for all enrolled students.'),
    ('01900000-0000-7001-8000-000000000503', 'gradebook:edit', 'Configure gradebook weights, categories, and manual grade overrides.')
ON CONFLICT DO NOTHING;

-- system_admin receives all base capabilities.
INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
CROSS JOIN capabilities c
WHERE r.slug = 'system_admin'
  AND c.key IN (
      'system:manage',
      'user:read',
      'user:manage',
      'role:assign',
      'category:read',
      'category:manage',
      'course:read',
      'course:create',
      'course:edit',
      'course:delete',
      'course:enroll_manage',
      'activity:read',
      'activity:manage',
      'assignment:submit',
      'assignment:grade',
      'quiz:manage',
      'quiz:attempt',
      'quiz:grade',
      'gradebook:view_own',
      'gradebook:view_all',
      'gradebook:edit'
  )
ON CONFLICT (role_id, capability_id) DO NOTHING;

-- course_creator manages course lifecycle within assigned scope.
INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
CROSS JOIN capabilities c
WHERE r.slug = 'course_creator'
  AND c.key IN (
      'user:read',
      'category:read',
      'course:read',
      'course:create',
      'course:edit',
      'course:delete',
      'course:enroll_manage',
      'activity:read'
  )
ON CONFLICT (role_id, capability_id) DO NOTHING;

-- teacher manages course delivery, activities, quizzes, enrollments, and grading.
INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
CROSS JOIN capabilities c
WHERE r.slug = 'teacher'
  AND c.key IN (
      'user:read',
      'category:read',
      'course:read',
      'course:edit',
      'course:enroll_manage',
      'activity:read',
      'activity:manage',
      'assignment:grade',
      'quiz:manage',
      'quiz:grade',
      'gradebook:view_all',
      'gradebook:edit'
  )
ON CONFLICT (role_id, capability_id) DO NOTHING;

-- student participates in courses, submits work, takes quizzes, and views own grades.
INSERT INTO role_capabilities (role_id, capability_id)
SELECT r.id, c.id
FROM roles r
CROSS JOIN capabilities c
WHERE r.slug = 'student'
  AND c.key IN (
      'category:read',
      'course:read',
      'activity:read',
      'assignment:submit',
      'quiz:attempt',
      'gradebook:view_own'
  )
ON CONFLICT (role_id, capability_id) DO NOTHING;

-- +goose Down
DELETE FROM role_capabilities
WHERE role_id IN (
    SELECT id FROM roles
    WHERE slug IN ('system_admin', 'course_creator', 'teacher', 'student')
      AND is_system = TRUE
)
AND capability_id IN (
    SELECT id FROM capabilities
    WHERE key IN (
        'system:manage',
        'user:read',
        'user:manage',
        'role:assign',
        'category:read',
        'category:manage',
        'course:read',
        'course:create',
        'course:edit',
        'course:delete',
        'course:enroll_manage',
        'activity:read',
        'activity:manage',
        'assignment:submit',
        'assignment:grade',
        'quiz:manage',
        'quiz:attempt',
        'quiz:grade',
        'gradebook:view_own',
        'gradebook:view_all',
        'gradebook:edit'
    )
);

DELETE FROM roles
WHERE slug IN ('system_admin', 'course_creator', 'teacher', 'student')
  AND is_system = TRUE;

DELETE FROM capabilities
WHERE key IN (
    'system:manage',
    'user:read',
    'user:manage',
    'role:assign',
    'category:read',
    'category:manage',
    'course:read',
    'course:create',
    'course:edit',
    'course:delete',
    'course:enroll_manage',
    'activity:read',
    'activity:manage',
    'assignment:submit',
    'assignment:grade',
    'quiz:manage',
    'quiz:attempt',
    'quiz:grade',
    'gradebook:view_own',
    'gradebook:view_all',
    'gradebook:edit'
);
