-- Spec 0008: channel connections (module integrations), inboxes and their members (module
-- inboxes). All three tables follow the RLS template of spec 0002. omni_app gets
-- privileges through the default privileges of spec 0002.
--
-- A connection is one account of a provider (a number, a bot, a mailbox). Its secrets are
-- stored encrypted (ADR-0040) and are NULL once it is disconnected. Its row is never
-- deleted while the company exists: other tables (contact identities, spec 0007) point to
-- it with a composite foreign key and its id never changes.

-- +goose Up
CREATE TABLE channel_connections (
    id                 uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider           text        NOT NULL CHECK (provider ~ '^[a-z][a-z0-9_]{1,31}$'),
    external_id        text        NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 255), -- the account at the provider; never a secret
    status             text        NOT NULL CHECK (status IN ('active', 'disconnected')),
    config             jsonb       NOT NULL DEFAULT '{}', -- non-secret fields of the provider
    credentials_enc    bytea       NULL,                  -- AES-256-GCM blob (ADR-0040)
    webhook_token_enc  bytea       NULL,                  -- the token, encrypted, to show the URL again
    webhook_token_hash bytea       NULL UNIQUE,           -- SHA-256 of the token, to look it up
    key_id             smallint    NULL CHECK (key_id > 0), -- key that sealed both blobs
    connected_at       timestamptz NULL,
    disconnected_at    timestamptz NULL,
    created_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),                               -- target of composite foreign keys
    CONSTRAINT channel_connections_state CHECK (
        (status = 'active'
            AND credentials_enc IS NOT NULL AND webhook_token_enc IS NOT NULL
            AND webhook_token_hash IS NOT NULL AND key_id IS NOT NULL
            AND connected_at IS NOT NULL AND disconnected_at IS NULL)
        OR
        (status = 'disconnected'
            AND credentials_enc IS NULL AND webhook_token_enc IS NULL
            AND webhook_token_hash IS NULL AND key_id IS NULL
            AND disconnected_at IS NOT NULL)
    )
);
-- One active connection per account in the whole platform, whichever company it is in.
CREATE UNIQUE INDEX channel_connections_active_account ON channel_connections (provider, external_id)
  WHERE status = 'active';

ALTER TABLE channel_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE channel_connections FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON channel_connections
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE inboxes (
    id                 uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    connection_id      uuid        NOT NULL UNIQUE,       -- one connection feeds one inbox
    name               citext      NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    reply_policy       text        NOT NULL DEFAULT 'open' CHECK (reply_policy IN ('open', 'assignee_only')), -- ADR-0030
    reopen_window_days smallint    NOT NULL DEFAULT 7 CHECK (reopen_window_days BETWEEN 0 AND 365),         -- ADR-0029; 0 = never reopen
    sender_name_style  text        NOT NULL DEFAULT 'friendly' CHECK (sender_name_style IN ('friendly', 'professional')),
    business_name      text        NULL CHECK (char_length(business_name) <= 100),
    version            integer     NOT NULL DEFAULT 1,    -- optimistic concurrency of the settings
    archived_at        timestamptz NULL,
    created_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),                               -- target of composite foreign keys (conversations, spec 0011)
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id)
);
-- Names are unique among the inboxes that are not archived (case-insensitive: citext).
CREATE UNIQUE INDEX inboxes_name ON inboxes (tenant_id, name) WHERE archived_at IS NULL;

ALTER TABLE inboxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE inboxes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inboxes
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE inbox_members (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    inbox_id   uuid        NOT NULL,
    user_id    uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (inbox_id, user_id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE,
    -- Crosses modules in the database only (Go imports are what the module boundary rule
    -- covers): leaving the company removes the person from every inbox in the same
    -- statement, and a person who is not a member can never be added.
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX inbox_members_by_user ON inbox_members (tenant_id, user_id);

ALTER TABLE inbox_members ENABLE ROW LEVEL SECURITY;
ALTER TABLE inbox_members FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON inbox_members
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE inbox_members;
DROP TABLE inboxes;
DROP TABLE channel_connections;
