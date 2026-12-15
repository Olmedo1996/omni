-- Spec 0023: health of each connection (periodic checks with the provider, alerts once per
-- change), the silence threshold of an inbox, rotation of the webhook URL token with a grace
-- period, and receipts that came in with the previous token.

-- +goose Up
-- One row per connection, overwritten by every check. state 'unknown' means not evaluated
-- yet. reasons and provider hold fixed codes and bounded provider values (spec 0023 §5.2),
-- never a token, a contact or the provider's raw text.
CREATE TABLE connection_health (
    connection_id      uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    state              text        NOT NULL DEFAULT 'unknown' CHECK (state IN ('unknown', 'ok', 'warning', 'problem')),
    -- [{"code": "...", "since": "..."}]: the active reasons and since when.
    reasons            jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(reasons) = 'array'),
    -- What the provider said of the account at the last answer, as bounded key/values.
    provider           jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(provider) = 'object'),
    -- Flags of the last provider answer (spec 0023 §5.1), kept so an evaluation between two
    -- provider checks uses them.
    provider_flags     jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(provider_flags) = 'object'),
    checked_at         timestamptz NULL,     -- last answer of the provider
    evaluated_at       timestamptz NULL,     -- last evaluation (provider or local signals)
    check_started_at   timestamptz NULL,     -- the claim of the check in flight (spec 0023 §6)
    next_check_at      timestamptz NOT NULL DEFAULT now(),
    check_requested_at timestamptz NULL,     -- last "check now", at most once a minute
    unknown_streak     smallint    NOT NULL DEFAULT 0 CHECK (unknown_streak >= 0),
    notified_state     text        NULL CHECK (notified_state IN ('ok', 'warning', 'problem')),
    -- An email about a problem went out and no recovery email yet.
    alerted_problem    boolean     NOT NULL DEFAULT false,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX connection_health_next_check ON connection_health (next_check_at);

ALTER TABLE connection_health ENABLE ROW LEVEL SECURITY;
ALTER TABLE connection_health FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON connection_health
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The previous webhook token, still accepted until webhook_token_prev_until (spec 0023 §4).
ALTER TABLE channel_connections
    ADD COLUMN webhook_token_prev_hash  bytea       NULL,
    ADD COLUMN webhook_token_prev_until timestamptz NULL;
CREATE UNIQUE INDEX channel_connections_prev_token ON channel_connections (webhook_token_prev_hash)
  WHERE webhook_token_prev_hash IS NOT NULL;
ALTER TABLE channel_connections ADD CONSTRAINT channel_connections_prev_token_shape CHECK (
    (webhook_token_prev_hash IS NULL) = (webhook_token_prev_until IS NULL)
    AND (status = 'active' OR webhook_token_prev_hash IS NULL)
);

-- Hours without receipts after which the inbox is "silent"; NULL: no silence alert.
ALTER TABLE inboxes
    ADD COLUMN silence_alert_hours smallint NULL CHECK (silence_alert_hours BETWEEN 1 AND 168);

ALTER TABLE webhook_receipts
    ADD COLUMN via_previous_token boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE webhook_receipts DROP COLUMN via_previous_token;
ALTER TABLE inboxes DROP COLUMN silence_alert_hours;
ALTER TABLE channel_connections DROP CONSTRAINT channel_connections_prev_token_shape;
DROP INDEX channel_connections_prev_token;
ALTER TABLE channel_connections
    DROP COLUMN webhook_token_prev_until,
    DROP COLUMN webhook_token_prev_hash;
DROP TABLE connection_health;
