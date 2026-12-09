-- +goose Up
CREATE TABLE institution_settings (
    key TEXT PRIMARY KEY CHECK (btrim(key) <> ''),
    payload JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(payload) = 'object'),
    metadata JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    updated_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Index the foreign key so deleting a user never scans institution_settings.
CREATE INDEX idx_institution_settings_updated_by
    ON institution_settings (updated_by)
    WHERE updated_by IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS institution_settings;
