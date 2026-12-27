-- Spec 0059: segmented campaigns with marketing consent. A contact's consent and its history,
-- the company's opt-out and opt-in keywords, the campaigns and one row per recipient. Every
-- table follows the RLS template of spec 0002; ids are UUIDv7 made in Go (ADR-0018).

-- +goose Up
ALTER TABLE contacts
    ADD COLUMN marketing_consent    text        NOT NULL DEFAULT 'unknown'
        CHECK (marketing_consent IN ('unknown', 'granted', 'revoked')),
    ADD COLUMN marketing_consent_at timestamptz NULL;

-- Who changed a contact's consent, when and how. Append-only.
CREATE TABLE contact_consent_events (
    id         uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_id uuid        NOT NULL,
    status     text        NOT NULL CHECK (status IN ('granted', 'revoked')),
    source     text        NOT NULL CHECK (source IN ('agent', 'keyword', 'email_link', 'api')),
    actor_id   uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    note       text        NULL CHECK (note IS NULL OR char_length(note) <= 280),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX contact_consent_events_by_contact ON contact_consent_events (tenant_id, contact_id, created_at DESC);
ALTER TABLE contact_consent_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_consent_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_consent_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
REVOKE UPDATE, DELETE ON contact_consent_events FROM omni_app;

-- The words that unsubscribe or subscribe again a contact who writes them, and the replies.
CREATE TABLE tenant_marketing_settings (
    tenant_id      uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    opt_out_words  text[]      NOT NULL DEFAULT ARRAY['BAJA', 'STOP', 'CANCELAR', 'UNSUBSCRIBE'],
    opt_out_reply  text        NOT NULL DEFAULT '' CHECK (char_length(opt_out_reply) <= 500),
    opt_in_words   text[]      NOT NULL DEFAULT ARRAY['ALTA', 'START'],
    opt_in_reply   text        NOT NULL DEFAULT '' CHECK (char_length(opt_in_reply) <= 500),
    version        integer     NOT NULL DEFAULT 1,
    updated_at     timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT marketing_words_count CHECK (cardinality(opt_out_words) <= 20 AND cardinality(opt_in_words) <= 20)
);
ALTER TABLE tenant_marketing_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE tenant_marketing_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON tenant_marketing_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE campaigns (
    id               uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name             text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    inbox_id         uuid        NOT NULL,
    -- The approved template and how each variable is filled: a fixed text or a field of
    -- the contact ({"1": {"text": "..."}} or {"1": {"field": "first_name"}}).
    template_name    text        NOT NULL CHECK (char_length(template_name) BETWEEN 1 AND 512),
    template_lang    text        NOT NULL CHECK (char_length(template_lang) BETWEEN 2 AND 15),
    variables        jsonb       NOT NULL DEFAULT '{}'::jsonb,
    -- The audience: a filter of contacts (spec 0038); a saved view only fills it in, and its
    -- id stays to name where it came from.
    audience_filter  jsonb       NOT NULL DEFAULT '{"conditions":[]}'::jsonb,
    audience_view_id uuid        NULL,
    consent_mode     text        NOT NULL DEFAULT 'granted' CHECK (consent_mode IN ('granted', 'not_revoked')),
    rate_per_minute  integer     NOT NULL DEFAULT 60 CHECK (rate_per_minute BETWEEN 1 AND 600),
    status           text        NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'scheduled', 'running', 'paused', 'completed', 'cancelled')),
    scheduled_at     timestamptz NULL,
    started_at       timestamptz NULL,
    finished_at      timestamptz NULL,
    next_batch_at    timestamptz NULL,
    pause_reason     text        NULL CHECK (pause_reason IS NULL OR char_length(pause_reason) <= 64),
    failures_in_row  integer     NOT NULL DEFAULT 0,
    created_by       uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    version          integer     NOT NULL DEFAULT 1,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT campaigns_scheduled_has_time CHECK (status <> 'scheduled' OR scheduled_at IS NOT NULL)
);
CREATE INDEX campaigns_by_created ON campaigns (tenant_id, created_at DESC, id);
-- The scheduler finds the campaigns due and the ones that run.
CREATE INDEX campaigns_due ON campaigns (scheduled_at) WHERE status = 'scheduled';
CREATE INDEX campaigns_running ON campaigns (next_batch_at) WHERE status = 'running';
ALTER TABLE campaigns ENABLE ROW LEVEL SECURITY;
ALTER TABLE campaigns FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON campaigns
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- One row per contact of a campaign: a campaign never sends twice to the same contact.
CREATE TABLE campaign_recipients (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    campaign_id     uuid        NOT NULL,
    contact_id      uuid        NOT NULL,
    status          text        NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'sending', 'sent', 'failed', 'skipped')),
    reason          text        NULL CHECK (reason IS NULL OR char_length(reason) <= 64),
    conversation_id uuid        NULL,
    message_id      uuid        NULL,
    sent_at         timestamptz NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (campaign_id, contact_id),
    FOREIGN KEY (tenant_id, campaign_id) REFERENCES campaigns (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX campaign_recipients_by_status ON campaign_recipients (tenant_id, campaign_id, status, id);
ALTER TABLE campaign_recipients ENABLE ROW LEVEL SECURITY;
ALTER TABLE campaign_recipients FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON campaign_recipients
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE campaign_recipients;
DROP TABLE campaigns;
DROP TABLE tenant_marketing_settings;
DROP TABLE contact_consent_events;
ALTER TABLE contacts
    DROP COLUMN marketing_consent_at,
    DROP COLUMN marketing_consent;
