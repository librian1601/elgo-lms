-- Queries owned by modules/certificate: certificate_templates and certificates.
-- Strictly isolated: names, titles, grades and completion come in through Go
-- ports and are stored as a snapshot; no other module's table is ever joined.

-- name: GetCertificateTemplateByCourse :one
SELECT id, course_id, title, is_enabled, auto_issue_on_completion, orientation,
       background_storage_key, background_mime, background_width, background_height,
       code_prefix, elements, transcript_config, metadata, created_by, updated_by, created_at, updated_at
FROM certificate_templates
WHERE course_id = @course_id;

-- name: LockCertificateTemplateByCourse :one
SELECT id, course_id, title, is_enabled, auto_issue_on_completion, orientation,
       background_storage_key, background_mime, background_width, background_height,
       code_prefix, elements, transcript_config, metadata, created_by, updated_by, created_at, updated_at
FROM certificate_templates
WHERE course_id = @course_id
FOR UPDATE;

-- name: CreateCertificateTemplate :execrows
-- Inserts nothing when the course already has a template.
INSERT INTO certificate_templates (
    id, course_id, title, is_enabled, auto_issue_on_completion, orientation,
    code_prefix, elements, transcript_config, created_by, updated_by
)
VALUES (
    @id, @course_id, @title, @is_enabled, @auto_issue_on_completion, @orientation,
    @code_prefix, @elements, @transcript_config, @actor_id, @actor_id
)
ON CONFLICT (course_id) DO NOTHING;

-- name: UpdateCertificateTemplate :one
-- Leaves the background alone; see SetCertificateTemplateBackground.
UPDATE certificate_templates
SET title = @title,
    is_enabled = @is_enabled,
    auto_issue_on_completion = @auto_issue_on_completion,
    orientation = @orientation,
    code_prefix = @code_prefix,
    elements = @elements,
    transcript_config = @transcript_config,
    updated_by = @actor_id,
    updated_at = NOW()
WHERE course_id = @course_id
RETURNING id, course_id, title, is_enabled, auto_issue_on_completion, orientation,
          background_storage_key, background_mime, background_width, background_height,
          code_prefix, elements, transcript_config, metadata, created_by, updated_by, created_at, updated_at;

-- name: SetCertificateTemplateBackground :one
UPDATE certificate_templates
SET background_storage_key = @background_storage_key,
    background_mime = @background_mime,
    background_width = @background_width,
    background_height = @background_height,
    updated_by = @actor_id,
    updated_at = NOW()
WHERE course_id = @course_id
RETURNING id, course_id, title, is_enabled, auto_issue_on_completion, orientation,
          background_storage_key, background_mime, background_width, background_height,
          code_prefix, elements, transcript_config, metadata, created_by, updated_by, created_at, updated_at;

-- name: ListReferencedCertificateBackgroundKeys :many
SELECT background_storage_key::text AS storage_key
FROM certificate_templates
WHERE background_storage_key IS NOT NULL;

-- name: ListCertificateBackgroundFiles :many
-- The backgrounds of the courses, for the purge of the recycle bin.
SELECT course_id, background_storage_key::text AS storage_key
FROM certificate_templates
WHERE course_id = ANY(@course_ids::uuid[]) AND background_storage_key IS NOT NULL;

-- name: CreateCertificate :one
-- Returns no row when the user already has a certificate in the course, whether
-- valid or revoked, so that issuing twice never makes a second one.
INSERT INTO certificates (
    id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
    institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at, metadata
)
VALUES (
    @id, @course_id, @template_id, @user_id, @certificate_code, @recipient_name, @course_title,
    @institution_name, @completion_date, @final_grade, @grade_snapshot, @issued_by, @issued_at, @metadata
)
ON CONFLICT (course_id, user_id) DO NOTHING
RETURNING id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
          institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at,
          revoked_at, revoked_by, revoke_reason, metadata;

-- name: GetCertificate :one
SELECT id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
       institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at,
       revoked_at, revoked_by, revoke_reason, metadata
FROM certificates
WHERE id = @id;

-- name: GetCertificateByCode :one
-- For the public verification, which must never see the grades: the snapshot stays
-- in the database. The lists below do not need it either.
SELECT id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
       institution_name, completion_date, final_grade, issued_by, issued_at,
       revoked_at, revoked_by, revoke_reason, metadata
FROM certificates
WHERE certificate_code = @certificate_code;

-- name: GetCertificateByCourseAndUser :one
SELECT id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
       institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at,
       revoked_at, revoked_by, revoke_reason, metadata
FROM certificates
WHERE course_id = @course_id AND user_id = @user_id;

-- name: ListCertificatesByCourse :many
SELECT id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
       institution_name, completion_date, final_grade, issued_by, issued_at,
       revoked_at, revoked_by, revoke_reason, metadata
FROM certificates
WHERE course_id = @course_id
ORDER BY issued_at DESC, id DESC;

-- name: ListCertificatesByUser :many
SELECT id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
       institution_name, completion_date, final_grade, issued_by, issued_at,
       revoked_at, revoked_by, revoke_reason, metadata
FROM certificates
WHERE user_id = @user_id
ORDER BY issued_at DESC, id DESC;

-- name: RevokeCertificate :one
-- Returns no row when the certificate is revoked already.
UPDATE certificates
SET revoked_at = @revoked_at::timestamptz,
    revoked_by = @revoked_by,
    revoke_reason = @revoke_reason
WHERE id = @id AND revoked_at IS NULL
RETURNING id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
          institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at,
          revoked_at, revoked_by, revoke_reason, metadata;

-- name: ReinstateCertificate :one
-- Returns no row when the certificate is valid already.
UPDATE certificates
SET revoked_at = NULL,
    revoked_by = NULL,
    revoke_reason = ''
WHERE id = @id AND revoked_at IS NOT NULL
RETURNING id, course_id, template_id, user_id, certificate_code, recipient_name, course_title,
          institution_name, completion_date, final_grade, grade_snapshot, issued_by, issued_at,
          revoked_at, revoked_by, revoke_reason, metadata;
