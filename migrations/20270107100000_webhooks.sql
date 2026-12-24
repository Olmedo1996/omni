-- Spec 0043 (part 2): outgoing webhooks.
--
-- webhooks: a destination of a company that hears some events, optionally of some inboxes
--   only (inbox_ids empty: all). The signing secret is sealed with the credentials keyring;
--   after a rotation the previous one keeps signing next to the new one until prev_until.
--   failing_since is when its deliveries started failing without a success in between: after
--   three days of that it is paused (status paused) and the administrators hear about it.
-- webhook_deliveries: one event sent to one webhook, with the exact body that is signed, so a
--   redelivery sends the same bytes. attempts counts the tries of the current round; a
--   redelivery starts a new round. Purged after seven days.

-- +goose Up
CREATE TABLE webhooks (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name            text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    url             text        NOT NULL CHECK (char_length(url) BETWEEN 1 AND 2048),
    events          text[]      NOT NULL CHECK (cardinality(events) > 0),
    inbox_ids       uuid[]      NOT NULL DEFAULT '{}',
    secret_enc      bytea       NOT NULL,
    key_id          smallint    NOT NULL,
    prev_secret_enc bytea       NULL,
    prev_key_id     smallint    NULL,
    prev_until      timestamptz NULL,
    status          text        NOT NULL CHECK (status IN ('active', 'paused')),
    paused_at       timestamptz NULL,
    failing_since   timestamptz NULL,
    version         integer     NOT NULL DEFAULT 1,
    created_by      uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    UNIQUE (tenant_id, id)
);
CREATE INDEX webhooks_tenant ON webhooks (tenant_id, created_at);

CREATE TABLE webhook_deliveries (
    id               uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    webhook_id       uuid        NOT NULL,
    event            text        NOT NULL,
    body             text        NOT NULL,
    status           text        NOT NULL CHECK (status IN ('pending', 'delivered', 'failed')),
    round            integer     NOT NULL DEFAULT 0,
    attempts         integer     NOT NULL DEFAULT 0,
    last_status_code integer     NULL,
    last_duration_ms integer     NULL,
    last_error       text        NULL CHECK (char_length(last_error) <= 200),
    next_attempt_at  timestamptz NULL,
    created_at       timestamptz NOT NULL,
    updated_at       timestamptz NOT NULL,
    delivered_at     timestamptz NULL,
    FOREIGN KEY (tenant_id, webhook_id) REFERENCES webhooks (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX webhook_deliveries_list ON webhook_deliveries (tenant_id, webhook_id, created_at DESC, id DESC);
CREATE INDEX webhook_deliveries_purge ON webhook_deliveries (created_at);

ALTER TABLE webhooks ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhooks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhooks
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
ALTER TABLE webhook_deliveries FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webhook_deliveries
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE webhook_deliveries;
DROP TABLE webhooks;
