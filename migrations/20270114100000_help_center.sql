-- Spec 0049: the public help center of each company over its knowledge base. help_centers,
-- knowledge_categories and knowledge_daily_stats follow the RLS template of spec 0002.
-- help_center_addresses is global (no RLS), like tenants: it maps the public address of a
-- help center to its company, so a page without a session finds the company and goes on in
-- that company's scope; it holds no data of customers. An old address of a company keeps
-- redirecting for 90 days.

-- +goose Up
CREATE TABLE help_centers (
    tenant_id     uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    enabled       boolean     NOT NULL DEFAULT false,
    slug          text        NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,38}[a-z0-9]$'),
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    welcome       text        NOT NULL DEFAULT '' CHECK (char_length(welcome) <= 300),
    color         text        NOT NULL DEFAULT '#2563eb' CHECK (color ~ '^#[0-9a-f]{6}$'),
    website_url   text        NOT NULL DEFAULT '' CHECK (char_length(website_url) <= 500),
    -- The web chat inbox of «Escribinos»; NULL: no button.
    chat_inbox_id uuid        NULL,
    noindex       boolean     NOT NULL DEFAULT false,
    -- The logo, PNG, JPEG or WebP up to 512 KB, served from /help/{slug}/logo.
    logo          bytea       NULL CHECK (octet_length(logo) <= 524288),
    logo_type     text        NULL CHECK (logo_type IN ('image/png', 'image/jpeg', 'image/webp')),
    version       integer     NOT NULL DEFAULT 1,
    updated_by    uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at    timestamptz NOT NULL,
    UNIQUE (slug),
    CHECK ((logo IS NULL) = (logo_type IS NULL)),
    FOREIGN KEY (tenant_id, chat_inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE SET NULL (chat_inbox_id)
);

CREATE TABLE help_center_addresses (
    slug            text        PRIMARY KEY,
    -- Named like sso_domain_routes.route_tenant_id: tenant_id is the column of tables under RLS.
    route_tenant_id uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    -- NULL: the current address; otherwise an old one that redirects until then.
    expires_at      timestamptz NULL
);
CREATE UNIQUE INDEX help_center_addresses_current ON help_center_addresses (route_tenant_id) WHERE expires_at IS NULL;

CREATE TABLE knowledge_categories (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    slug        text        NOT NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,78}[a-z0-9])?$'),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 300),
    position    integer     NOT NULL DEFAULT 0,
    version     integer     NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, slug),
    UNIQUE (tenant_id, name)
);

ALTER TABLE knowledge_sources
    ADD COLUMN public        boolean NOT NULL DEFAULT false,
    ADD COLUMN category_id   uuid    NULL,
    ADD COLUMN slug          text    NULL CHECK (slug ~ '^[a-z0-9]([a-z0-9-]{0,118}[a-z0-9])?$'),
    ADD COLUMN previous_slug text    NULL,
    ADD CONSTRAINT knowledge_sources_public_kind CHECK (NOT public OR kind IN ('article', 'faq')),
    ADD CONSTRAINT knowledge_sources_category FOREIGN KEY (tenant_id, category_id)
        REFERENCES knowledge_categories (tenant_id, id) ON DELETE SET NULL (category_id);
CREATE UNIQUE INDEX knowledge_sources_slug ON knowledge_sources (tenant_id, slug) WHERE slug IS NOT NULL;
CREATE INDEX knowledge_sources_public ON knowledge_sources (tenant_id, category_id) WHERE public AND status = 'published';

-- One row per reader, article and day: a view and the reader's vote of that day. The reader
-- is a hash with a daily salt that is never stored, so a row does not say who read.
CREATE TABLE knowledge_daily_stats (
    tenant_id uuid     NOT NULL,
    source_id uuid     NOT NULL,
    day       date     NOT NULL,
    reader    bytea    NOT NULL CHECK (octet_length(reader) = 16),
    viewed    boolean  NOT NULL DEFAULT false,
    vote      smallint NULL CHECK (vote IN (-1, 1)),
    PRIMARY KEY (tenant_id, source_id, day, reader),
    FOREIGN KEY (tenant_id, source_id) REFERENCES knowledge_sources (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX knowledge_daily_stats_day ON knowledge_daily_stats (tenant_id, day);

ALTER TABLE help_centers ENABLE ROW LEVEL SECURITY;
ALTER TABLE help_centers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON help_centers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE knowledge_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_categories FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON knowledge_categories
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE knowledge_daily_stats ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_daily_stats FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON knowledge_daily_stats
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE knowledge_daily_stats;
DROP INDEX knowledge_sources_public;
DROP INDEX knowledge_sources_slug;
ALTER TABLE knowledge_sources
    DROP CONSTRAINT knowledge_sources_category,
    DROP CONSTRAINT knowledge_sources_public_kind,
    DROP COLUMN previous_slug,
    DROP COLUMN slug,
    DROP COLUMN category_id,
    DROP COLUMN public;
DROP TABLE knowledge_categories;
DROP TABLE help_center_addresses;
DROP TABLE help_centers;
