-- Spec 0020: what the first real channel (WhatsApp Cloud API) needs of the core. Every
-- change is additive: nullable columns or columns with a default.
--
-- contact_identities.last_inbound_at: when the contact last wrote on that connection, as the
-- provider timestamps it. It decides the reply window (WhatsApp: 24 h). It only moves forward
-- (GREATEST), so out-of-order webhooks never shorten the window.
--
-- messages: what kind of content a message is (a WhatsApp image arrives as a placeholder card
-- until the attachments spec), the template it was sent with, and what the provider says it
-- costs (pricing category and whether it is billable; the last report wins). A template
-- message keeps the values of its variables so the delivery job can send it.
--
-- channel_connections: whether the provider accepts the stored credentials. A send that the
-- provider refuses for an expired or revoked token marks them invalid once; replacing the
-- credentials bumps credentials_version, so a refusal of the old token never invalidates a
-- new one (the UPDATE compares the version it read).

-- +goose Up
ALTER TABLE contact_identities ADD COLUMN last_inbound_at timestamptz NULL;

ALTER TABLE messages
    ADD COLUMN content_type text NOT NULL DEFAULT 'text'
        CHECK (content_type IN ('text', 'image', 'audio', 'video', 'document', 'sticker',
                                'location', 'contacts', 'unsupported', 'template')),
    ADD COLUMN template_name     text    NULL CHECK (char_length(template_name) BETWEEN 1 AND 512),
    ADD COLUMN template_language text    NULL CHECK (char_length(template_language) BETWEEN 1 AND 16),
    -- The values of the body variables, kept so the delivery job can send them (an object
    -- of short strings; the rendered text is in body).
    ADD COLUMN template_variables jsonb  NULL
        CHECK (template_variables IS NULL OR (jsonb_typeof(template_variables) = 'object'
                                              AND octet_length(template_variables::text) <= 32768)),
    ADD COLUMN pricing_category  text    NULL CHECK (char_length(pricing_category) BETWEEN 1 AND 64),
    ADD COLUMN billable          boolean NULL;
ALTER TABLE messages ADD CONSTRAINT messages_template_named
    CHECK (content_type <> 'template' OR (template_name IS NOT NULL AND template_language IS NOT NULL));

ALTER TABLE channel_connections
    ADD COLUMN credentials_state    text        NOT NULL DEFAULT 'ok'
        CHECK (credentials_state IN ('ok', 'invalid')),
    ADD COLUMN credentials_state_at timestamptz NULL,
    ADD COLUMN credentials_version  integer     NOT NULL DEFAULT 1 CHECK (credentials_version > 0);

-- +goose Down
ALTER TABLE channel_connections
    DROP COLUMN credentials_version,
    DROP COLUMN credentials_state_at,
    DROP COLUMN credentials_state;
ALTER TABLE messages DROP CONSTRAINT messages_template_named;
ALTER TABLE messages
    DROP COLUMN billable,
    DROP COLUMN pricing_category,
    DROP COLUMN template_variables,
    DROP COLUMN template_language,
    DROP COLUMN template_name,
    DROP COLUMN content_type;
ALTER TABLE contact_identities DROP COLUMN last_inbound_at;
