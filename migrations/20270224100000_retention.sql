-- Spec 0085: how long a company keeps its conversations and files. Off until an administrator
-- sets it; omni then deletes, once a day, the resolved conversations and the files older than
-- that, except in conversations with the keep tag.

-- +goose Up
CREATE TABLE retention_settings (
    tenant_id          uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    conversations_days smallint    NULL CHECK (conversations_days BETWEEN 30 AND 3650),
    files_days         smallint    NULL CHECK (files_days BETWEEN 7 AND 3650),
    keep_tag           text        NULL CHECK (char_length(keep_tag) BETWEEN 1 AND 32),
    version            integer     NOT NULL DEFAULT 1,
    updated_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    -- What the last run deleted, for the settings page.
    last_run_at        timestamptz NULL,
    last_conversations integer     NOT NULL DEFAULT 0,
    last_files         integer     NOT NULL DEFAULT 0
);
ALTER TABLE retention_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE retention_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON retention_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The resolved conversations by when, for the daily deletion.
CREATE INDEX conversations_resolved_at ON conversations (tenant_id, resolved_at) WHERE status = 'resolved';

-- +goose Down
DROP INDEX conversations_resolved_at;
DROP TABLE retention_settings;
