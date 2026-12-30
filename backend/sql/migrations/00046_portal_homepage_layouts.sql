-- M7-11: Visual Homepage Builder (modules/site).
--
-- portal_homepage_layouts holds the layout of the public home page as typed
-- JSON (schema_version 1): sections, their columns, and the widgets in them.
-- The site module validates and cleans every layout before it is stored, so no
-- column ever holds raw HTML, script or CSS of a client.
--
-- draft_layout is what an administrator is working on; NULL means there is no
-- draft. published_layout is what visitors see; NULL means the built-in home
-- page. version grows with every change, so that two administrators cannot
-- overwrite each other unnoticed.
--
-- draft_updated_by and published_by hold iam user ids without a foreign key,
-- like site_legal_pages.updated_by: the site module resolves nobody by them.

-- +goose Up
CREATE TABLE portal_homepage_layouts (
    slug             TEXT PRIMARY KEY DEFAULT 'home' CHECK (slug = 'home'),
    draft_layout     JSONB CHECK (jsonb_typeof(draft_layout) = 'object'),
    published_layout JSONB CHECK (jsonb_typeof(published_layout) = 'object'),
    draft_updated_at TIMESTAMPTZ,
    draft_updated_by UUID,
    published_at     TIMESTAMPTZ,
    published_by     UUID,
    version          INT NOT NULL DEFAULT 1 CHECK (version >= 1),
    metadata         JSONB NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_portal_homepage_layouts_published CHECK (
        (published_layout IS NULL) = (published_at IS NULL)
    )
);

INSERT INTO portal_homepage_layouts (slug) VALUES ('home');

-- +goose Down
DROP TABLE portal_homepage_layouts;
