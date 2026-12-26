-- Spec 0052: reminders of a person about a conversation, and their notice reason.
-- +goose Up
CREATE TABLE reminders (
    id               uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id  uuid        NOT NULL,
    user_id          uuid        NOT NULL,  -- who gets the notice
    created_by       uuid        NULL,      -- NULL once that person left the company
    due_at           timestamptz NOT NULL,
    note             text        NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    only_if_no_reply boolean     NOT NULL DEFAULT false,
    status           text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'due', 'done', 'cancelled')),
    -- When the reminder was set or last moved, and the position of the last contact message
    -- then: a contact message after it cancels an only_if_no_reply reminder (§5.3).
    armed_at         timestamptz NOT NULL,
    armed_seq        bigint      NOT NULL DEFAULT 0 CHECK (armed_seq >= 0),
    notified_at      timestamptz NULL,
    done_at          timestamptz NULL,
    client_id        text        NULL CHECK (client_id IS NULL OR char_length(client_id) BETWEEN 1 AND 100),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, created_by) REFERENCES memberships (tenant_id, user_id) ON DELETE SET NULL (created_by)
);
CREATE UNIQUE INDEX reminders_client ON reminders (tenant_id, user_id, client_id) WHERE client_id IS NOT NULL;
CREATE INDEX reminders_due ON reminders (tenant_id, due_at) WHERE status = 'pending';
CREATE INDEX reminders_person ON reminders (tenant_id, user_id, status, due_at, id);
CREATE INDEX reminders_conversation ON reminders (tenant_id, conversation_id);
CREATE INDEX reminders_old ON reminders (updated_at) WHERE status IN ('done', 'cancelled');
ALTER TABLE reminders ENABLE ROW LEVEL SECURITY;
ALTER TABLE reminders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON reminders
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder'));
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder'));

-- +goose Down
DELETE FROM notification_preferences WHERE reason = 'reminder';
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed'));
DELETE FROM notifications WHERE reason = 'reminder';
ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed'));
DROP TABLE reminders;
