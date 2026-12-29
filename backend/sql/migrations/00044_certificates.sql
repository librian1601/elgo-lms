-- M7-08: Dynamic E-Certificates & Public QR Verification (modules/certificate).
--
-- certificate_templates holds one visual template per course: page orientation,
-- an optional background image in platform/storage, and the placed elements as
-- JSON, which the module validates strictly before every write. transcript_config
-- holds the settings of the optional second page: its mode, title, switches and
-- the scale that turns a percentage into a letter and a predicate.
--
-- certificates holds the issued documents. The recipient, course, institution,
-- completion date and grade are a snapshot taken when the certificate is issued,
-- so that later renames never change an official document. UNIQUE (course_id,
-- user_id) makes automatic and manual issuance idempotent: a revoked certificate
-- is reinstated in its own row and keeps its code. metadata keeps the locale and
-- time zone the document is printed in. grade_snapshot keeps the components of the
-- final grade, the final percentage, and the letters and predicates with the scale
-- they were read from; it is never part of the public verification.

-- +goose Up
CREATE TABLE certificate_templates (
    id                       UUID PRIMARY KEY,
    course_id                UUID NOT NULL UNIQUE REFERENCES courses(id) ON DELETE CASCADE,
    title                    TEXT NOT NULL DEFAULT '' CHECK (char_length(title) <= 200),
    is_enabled               BOOLEAN NOT NULL DEFAULT FALSE,
    auto_issue_on_completion BOOLEAN NOT NULL DEFAULT TRUE,
    orientation              TEXT NOT NULL DEFAULT 'landscape' CHECK (orientation IN ('landscape', 'portrait')),
    background_storage_key   TEXT,
    background_mime          TEXT CHECK (background_mime IN ('image/png', 'image/jpeg')),
    background_width         INT CHECK (background_width > 0),
    background_height        INT CHECK (background_height > 0),
    code_prefix              TEXT NOT NULL DEFAULT 'ELGO' CHECK (code_prefix ~ '^[A-Z0-9]{1,16}$'),
    elements                 JSONB NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(elements) = 'array'),
    transcript_config        JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(transcript_config) = 'object'),
    metadata                 JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    updated_by               UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at               TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    -- A background is described completely or not at all.
    CONSTRAINT chk_certificate_templates_background CHECK (
        num_nulls(background_storage_key, background_mime, background_width, background_height) IN (0, 4)
    )
);

CREATE INDEX idx_certificate_templates_created_by
    ON certificate_templates (created_by)
    WHERE created_by IS NOT NULL;

CREATE INDEX idx_certificate_templates_updated_by
    ON certificate_templates (updated_by)
    WHERE updated_by IS NOT NULL;

CREATE TABLE certificates (
    id               UUID PRIMARY KEY,
    course_id        UUID NOT NULL REFERENCES courses(id) ON DELETE CASCADE,
    template_id      UUID REFERENCES certificate_templates(id) ON DELETE SET NULL,
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    certificate_code TEXT NOT NULL UNIQUE CHECK (btrim(certificate_code) <> ''),
    recipient_name   TEXT NOT NULL CHECK (btrim(recipient_name) <> ''),
    course_title     TEXT NOT NULL,
    institution_name TEXT NOT NULL DEFAULT '',
    completion_date  TIMESTAMPTZ NOT NULL,
    final_grade      TEXT NOT NULL DEFAULT '',
    grade_snapshot   JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(grade_snapshot) = 'object'),
    issued_by        UUID REFERENCES users(id) ON DELETE SET NULL,
    issued_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at       TIMESTAMPTZ,
    revoked_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    revoke_reason    TEXT NOT NULL DEFAULT '' CHECK (char_length(revoke_reason) <= 500),
    metadata         JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    CONSTRAINT uq_certificates_course_user UNIQUE (course_id, user_id)
);

CREATE INDEX idx_certificates_user_issued
    ON certificates (user_id, issued_at DESC);

CREATE INDEX idx_certificates_course_issued
    ON certificates (course_id, issued_at DESC);

-- Foreign keys with ON DELETE SET NULL look their rows up by these columns.
CREATE INDEX idx_certificates_template
    ON certificates (template_id)
    WHERE template_id IS NOT NULL;

CREATE INDEX idx_certificates_issued_by
    ON certificates (issued_by)
    WHERE issued_by IS NOT NULL;

CREATE INDEX idx_certificates_revoked_by
    ON certificates (revoked_by)
    WHERE revoked_by IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS certificates;
DROP TABLE IF EXISTS certificate_templates;
