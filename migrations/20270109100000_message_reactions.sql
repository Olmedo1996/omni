-- Spec 0045: reactions to messages.
--
-- message_reactions: one emoji per actor per message. actor is who it speaks for:
--   contact  the contact, from WhatsApp, Telegram or the web widget (user_id NULL);
--   business the company, on a message of a channel that carries reactions: one per
--            message, whoever of the team put it last (user_id); it is sent to the contact;
--   user     one person of the team, on a note or a message of a channel without
--            reactions: never sent, seen only in the panel.
--   The business row keeps what was last sent (sent_emoji, provider_id) and the state of
--   the send. A removed reaction is a deleted row, except the business one, which stays
--   with emoji '' until its removal is sent, and the contact one keeps emoji '' so an older
--   event arriving late cannot bring a removed reaction back.

-- +goose Up
CREATE TABLE message_reactions (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    message_id      uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    actor           text        NOT NULL CHECK (actor IN ('contact', 'business', 'user')),
    user_id         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    -- The person whose own reaction this is (actor user); NULL otherwise. Kept apart from
    -- user_id so the key survives the person being removed.
    owner_id        uuid        NULL,
    emoji           text        NOT NULL CHECK (octet_length(emoji) <= 32),
    reacted_at      timestamptz NOT NULL,
    sent_emoji      text        NULL CHECK (octet_length(sent_emoji) <= 32),
    provider_id     text        NULL CHECK (char_length(provider_id) <= 255),
    delivery        text        NULL CHECK (delivery IN ('pending', 'sent', 'failed')),
    failure_code    text        NULL CHECK (char_length(failure_code) <= 64),
    updated_at      timestamptz NOT NULL,
    CHECK ((actor = 'user') = (owner_id IS NOT NULL)),
    CHECK (actor = 'business' OR (delivery IS NULL AND sent_emoji IS NULL AND provider_id IS NULL)),
    CHECK (actor <> 'user' OR emoji <> ''),
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX message_reactions_actor
    ON message_reactions (tenant_id, message_id, actor, coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid));
CREATE INDEX message_reactions_conversation ON message_reactions (tenant_id, conversation_id);
CREATE INDEX message_reactions_provider ON message_reactions (tenant_id, provider_id) WHERE provider_id IS NOT NULL;

ALTER TABLE message_reactions ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_reactions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_reactions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE message_reactions;
