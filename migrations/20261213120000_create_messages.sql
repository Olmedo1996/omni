-- Spec 0012: messages of a conversation (module conversations). RLS template of spec 0002.
--
-- Position (seq, ADR-0021) is handed out under the lock of the conversation row, so it is
-- strictly increasing without gaps. Idempotency is in the database: one row per
-- client_message_id (retries of the composer) and one per provider message id (replays of a
-- provider).

-- +goose Up
CREATE TABLE messages (
    id                  uuid        PRIMARY KEY,
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id     uuid        NOT NULL,
    seq                 bigint      NOT NULL CHECK (seq > 0),
    direction           text        NOT NULL CHECK (direction IN ('incoming', 'outgoing')),
    kind                text        NOT NULL CHECK (kind IN ('message', 'note')),
    body                text        NOT NULL CHECK (length(body) BETWEEN 1 AND 20000),
    sender_type         text        NOT NULL CHECK (sender_type IN ('contact', 'user', 'system')),
    sender_id           uuid        NULL,
    client_message_id   text        NULL CHECK (length(client_message_id) BETWEEN 1 AND 100),
    connection_id       uuid        NULL,
    provider_message_id text        NULL CHECK (length(provider_message_id) BETWEEN 1 AND 255),
    -- none: internal notes and incoming messages. unknown: the provider never told.
    delivery_status     text        NOT NULL DEFAULT 'none'
        CHECK (delivery_status IN ('none', 'pending', 'sent', 'delivered', 'read', 'failed', 'unknown')),
    failure_code        text        NULL,
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (conversation_id, seq),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT messages_note_is_internal CHECK (kind <> 'note' OR (direction = 'outgoing' AND delivery_status = 'none'))
);
CREATE UNIQUE INDEX messages_client_id ON messages (conversation_id, client_message_id)
  WHERE client_message_id IS NOT NULL;
CREATE UNIQUE INDEX messages_provider_id ON messages (connection_id, provider_message_id)
  WHERE provider_message_id IS NOT NULL;

ALTER TABLE messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON messages
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE messages;
