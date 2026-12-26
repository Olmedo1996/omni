-- Spec 0055 part 2: editing and deleting messages.
--
-- messages.edit_version: bumped by every edit; an edit names the version it read, so two
--   edits at once cannot both win (the second is a conflict).
-- messages.edited_at: when the text last changed (an edit of the team or of the contact).
-- messages.deleted_at, deleted_by, deleted_by_contact: who took the message back. The team
--   (deleted_by, NULL when the person was removed) empties it: its text, place and files go.
--   The contact (deleted_by_contact) empties it too, but its last text stays in
--   message_versions for administrators, because the company had already received it.
-- message_versions: the earlier texts of a message, newest last. retracted marks the text a
--   contact took back. Customer content: never in a log.

-- webhook_receipts.kind 'edit': a provider says the contact changed a message (Telegram).

-- +goose Up
ALTER TABLE webhook_receipts DROP CONSTRAINT webhook_receipts_kind_check;
ALTER TABLE webhook_receipts ADD CONSTRAINT webhook_receipts_kind_check
    CHECK (kind IN ('message', 'status', 'echo', 'reaction', 'edit'));

ALTER TABLE messages
    ADD COLUMN edit_version       integer     NOT NULL DEFAULT 1 CHECK (edit_version >= 1),
    ADD COLUMN edited_at          timestamptz NULL,
    ADD COLUMN deleted_at         timestamptz NULL,
    ADD COLUMN deleted_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    ADD COLUMN deleted_by_contact boolean     NOT NULL DEFAULT false,
    ADD CONSTRAINT messages_deleted_by CHECK (deleted_at IS NOT NULL OR (deleted_by IS NULL AND NOT deleted_by_contact));

-- What the contact deleted before this spec is marked as such (spec 0051 cleared its text).
UPDATE messages SET deleted_at = updated_at, deleted_by_contact = true WHERE content_type = 'deleted';

CREATE TABLE message_versions (
    id         uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    message_id uuid        NOT NULL,
    body       text        NOT NULL CHECK (char_length(body) <= 20000),
    format     text        NOT NULL CHECK (format IN ('text', 'markdown')),
    retracted  boolean     NOT NULL DEFAULT false,
    -- When this text stopped being the current one.
    created_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX message_versions_message ON message_versions (tenant_id, message_id, created_at);

ALTER TABLE message_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_versions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DELETE FROM webhook_receipts WHERE kind = 'edit';
ALTER TABLE webhook_receipts DROP CONSTRAINT webhook_receipts_kind_check;
ALTER TABLE webhook_receipts ADD CONSTRAINT webhook_receipts_kind_check
    CHECK (kind IN ('message', 'status', 'echo', 'reaction'));
DROP TABLE message_versions;
ALTER TABLE messages
    DROP CONSTRAINT messages_deleted_by,
    DROP COLUMN deleted_by_contact,
    DROP COLUMN deleted_by,
    DROP COLUMN deleted_at,
    DROP COLUMN edited_at,
    DROP COLUMN edit_version;
