-- Spec 0028: the web widget. A widget is a channel connection with provider 'webchat' (its
-- secret for verified identities lives encrypted in the connection's credentials, like any
-- credential). This adds its look and rules, the visitors of each widget and what the widget
-- keeps per conversation. RLS template of spec 0002 on every new table.

-- +goose Up
CREATE TABLE webchat_widgets (
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    connection_id    uuid        NOT NULL,
    color            text        NOT NULL DEFAULT '#1f93ff' CHECK (color ~ '^#[0-9a-f]{6}$'),
    welcome_title    text        NOT NULL DEFAULT '' CHECK (char_length(welcome_title) <= 80),
    welcome_tagline  text        NOT NULL DEFAULT '' CHECK (char_length(welcome_tagline) <= 240),
    reply_time       text        NOT NULL DEFAULT 'few_minutes' CHECK (reply_time IN ('few_minutes', 'few_hours', 'one_day')),
    position         text        NOT NULL DEFAULT 'right' CHECK (position IN ('right', 'left')),
    locale           text        NOT NULL DEFAULT 'es' CHECK (locale IN ('es', 'en')),
    prechat_enabled  boolean     NOT NULL DEFAULT false,
    prechat_message  text        NOT NULL DEFAULT '' CHECK (char_length(prechat_message) <= 240),
    prechat_name     text        NOT NULL DEFAULT 'optional' CHECK (prechat_name IN ('off', 'optional', 'required')),
    prechat_email    text        NOT NULL DEFAULT 'required' CHECK (prechat_email IN ('off', 'optional', 'required')),
    prechat_phone    text        NOT NULL DEFAULT 'off' CHECK (prechat_phone IN ('off', 'optional', 'required')),
    email_collect    boolean     NOT NULL DEFAULT true,  -- ask an anonymous visitor for an email after the first message
    end_conversation boolean     NOT NULL DEFAULT true,  -- the visitor may resolve the conversation
    allowed_domains  text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(allowed_domains) <= 50), -- empty: any site
    hmac_required    boolean     NOT NULL DEFAULT false,
    version          integer     NOT NULL DEFAULT 1,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, connection_id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id) ON DELETE CASCADE
);

-- A visitor is a browser of the site holding an opaque token (only its hash is kept). It is
-- an identity of a contact on the connection: anonymous, or verified with the HMAC.
CREATE TABLE widget_visitors (
    id                  uuid        PRIMARY KEY,
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    connection_id       uuid        NOT NULL,
    contact_id          uuid,
    token_hash          bytea       NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    verified_identifier text        NULL CHECK (char_length(verified_identifier) BETWEEN 1 AND 255),
    origin              text        NOT NULL CHECK (char_length(origin) BETWEEN 1 AND 255), -- the site that opened the session
    page_url            text        NULL CHECK (char_length(page_url) <= 2048),            -- where the visitor last wrote
    locale              text        NULL CHECK (char_length(locale) <= 16),
    browser             text        NULL CHECK (char_length(browser) <= 64),               -- family and system only
    expires_at          timestamptz NOT NULL,          -- sliding: each session moves it forward
    revoked_at          timestamptz NULL,
    online_until        timestamptz NULL,              -- the widget is open while now() is before it
    created_at          timestamptz NOT NULL DEFAULT now(),
    last_active_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX widget_visitors_contact ON widget_visitors (tenant_id, contact_id);
CREATE INDEX widget_visitors_expired ON widget_visitors (expires_at);

ALTER TABLE webchat_widgets ENABLE ROW LEVEL SECURITY;
ALTER TABLE webchat_widgets FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webchat_widgets
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE widget_visitors ENABLE ROW LEVEL SECURITY;
ALTER TABLE widget_visitors FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON widget_visitors
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- What the widget keeps per conversation: the email card is shown once, the email notice
-- goes at most every 30 minutes, and how far the visitor read.
CREATE TABLE webchat_conversations (
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    email_asked_at  timestamptz NULL,
    notice_sent_at  timestamptz NULL,
    seen_seq        bigint      NOT NULL DEFAULT 0 CHECK (seen_seq >= 0),
    PRIMARY KEY (tenant_id, conversation_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE webchat_conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE webchat_conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON webchat_conversations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE webchat_conversations;
DROP TABLE widget_visitors;
DROP TABLE webchat_widgets;
