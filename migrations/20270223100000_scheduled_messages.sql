-- Spec 0083: a reply written now and sent by omni at a chosen time, as the person who wrote it.

-- +goose Up
CREATE TABLE scheduled_messages (
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    id              uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    author_id       uuid        NOT NULL,
    body            text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 20000),
    format          text        NOT NULL DEFAULT 'text' CHECK (format IN ('text', 'markdown')),
    send_at         timestamptz NOT NULL,
    -- Skip it when the contact writes after it was scheduled: a follow-up that is no longer needed.
    cancel_on_reply boolean     NOT NULL DEFAULT true,
    status          text        NOT NULL DEFAULT 'pending'
                                CHECK (status IN ('pending', 'sent', 'skipped', 'failed', 'cancelled')),
    -- Why it was skipped or failed: contact_replied, conversation_resolved, window_closed, ...
    reason          text        NULL CHECK (char_length(reason) BETWEEN 1 AND 64),
    message_id      uuid        NULL,
    client_id       text        NOT NULL CHECK (char_length(client_id) BETWEEN 1 AND 100),
    version         integer     NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, id),
    UNIQUE (tenant_id, conversation_id, client_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    -- Leaving the company removes what the person left scheduled: nobody sends in their name.
    FOREIGN KEY (tenant_id, author_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);

CREATE INDEX scheduled_messages_due ON scheduled_messages (tenant_id, send_at) WHERE status = 'pending';
CREATE INDEX scheduled_messages_conversation ON scheduled_messages (tenant_id, conversation_id, send_at);

ALTER TABLE scheduled_messages ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduled_messages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON scheduled_messages
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE scheduled_messages;
