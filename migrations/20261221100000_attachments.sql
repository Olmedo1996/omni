-- Spec 0029: attachments and locations. A file sent or received in a conversation is an
-- attachment row; its bytes live in S3 under t/{tenant}/a/{id} (ADR-0032). An upload has no
-- message until it is sent; a widget visitor may upload before their conversation exists.
-- Deleting a row (directly or in cascade) records its key in attachment_deletions, so the
-- sweep job deletes the object in S3 outside any transaction.

-- +goose Up
CREATE TABLE attachments (
    id                  uuid        PRIMARY KEY,
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id     uuid        NULL,
    visitor_id          uuid        NULL,  -- a widget upload made before the conversation exists
    message_id          uuid        NULL,  -- NULL while it is an upload not sent yet
    position            smallint    NULL CHECK (position BETWEEN 0 AND 9),
    uploaded_by_type    text        NOT NULL CHECK (uploaded_by_type IN ('user', 'visitor', 'provider')),
    uploaded_by_id      uuid        NULL,
    kind                text        NOT NULL CHECK (kind IN ('image', 'audio', 'video', 'document', 'archive')),
    filename            text        NOT NULL DEFAULT '' CHECK (char_length(filename) <= 255),
    content_type        text        NOT NULL CHECK (char_length(content_type) BETWEEN 1 AND 255),
    size_bytes          bigint      NOT NULL DEFAULT 0 CHECK (size_bytes >= 0),
    sha256              bytea       NULL CHECK (octet_length(sha256) = 32),
    status              text        NOT NULL CHECK (status IN ('pending', 'ready', 'failed')),
    failure_reason      text        NULL
        CHECK (failure_reason IN ('too_large', 'type_not_allowed', 'unavailable', 'kind_not_accepted')),
    provider_media_ref  text        NULL CHECK (char_length(provider_media_ref) BETWEEN 1 AND 1024),
    provider_message_id text        NULL CHECK (char_length(provider_message_id) BETWEEN 1 AND 255),
    created_at          timestamptz NOT NULL DEFAULT now(),
    updated_at          timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (message_id, position),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, visitor_id) REFERENCES widget_visitors (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT attachments_has_owner CHECK (conversation_id IS NOT NULL OR (visitor_id IS NOT NULL AND message_id IS NULL)),
    CONSTRAINT attachments_position_with_message CHECK ((message_id IS NULL) = (position IS NULL)),
    CONSTRAINT attachments_failed_has_reason CHECK ((status = 'failed') = (failure_reason IS NOT NULL))
);
CREATE INDEX attachments_message ON attachments (tenant_id, message_id) WHERE message_id IS NOT NULL;
CREATE INDEX attachments_conversation ON attachments (tenant_id, conversation_id);
CREATE INDEX attachments_unsent ON attachments (created_at) WHERE message_id IS NULL;
-- A delivery report for one of the provider messages a file was sent as (spec 0029 §5.4).
CREATE INDEX attachments_provider_message ON attachments (tenant_id, provider_message_id)
    WHERE provider_message_id IS NOT NULL;

ALTER TABLE attachments ENABLE ROW LEVEL SECURITY;
ALTER TABLE attachments FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON attachments
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Objects to delete in S3. Only the key is kept (it names the company itself), so a company
-- deleted with its rows still has its files removed: the table is global, without tenant_id,
-- and the sweep reads it without a company. The rows are written only by the trigger below,
-- which runs as whoever deletes the attachment (no SECURITY DEFINER, spec 0005): that role
-- already passed the RLS of attachments, so it only records keys of rows it could delete.
-- The application never updates a key.
CREATE TABLE attachment_deletions (
    storage_key text        PRIMARY KEY CHECK (storage_key ~ '^t/[0-9a-f-]{36}/a/[0-9a-f-]{36}$'),
    created_at  timestamptz NOT NULL DEFAULT now()
);
REVOKE UPDATE ON attachment_deletions FROM omni_app;

-- +goose StatementBegin
CREATE FUNCTION attachments_record_deletion() RETURNS trigger
LANGUAGE plpgsql SET search_path = public, pg_temp AS $$
BEGIN
    INSERT INTO attachment_deletions (storage_key)
    VALUES ('t/' || OLD.tenant_id::text || '/a/' || OLD.id::text)
    ON CONFLICT (storage_key) DO NOTHING;
    RETURN OLD;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION attachments_record_deletion() FROM PUBLIC;
CREATE TRIGGER attachments_deleted AFTER DELETE ON attachments
    FOR EACH ROW EXECUTE FUNCTION attachments_record_deletion();

-- A message may carry only files: the body may be empty (the service requires text or
-- files). Media stored before this spec had the type as its body; it becomes empty.
ALTER TABLE messages DROP CONSTRAINT messages_body_check;
ALTER TABLE messages ADD CONSTRAINT messages_body_check CHECK (length(body) BETWEEN 0 AND 20000);
UPDATE messages SET body = ''
 WHERE content_type IN ('image', 'audio', 'video', 'document', 'sticker', 'location', 'contacts', 'unsupported')
   AND body = content_type;

-- A shared location (spec 0029 §5.12): both coordinates or none, in range.
ALTER TABLE messages
    ADD COLUMN location_latitude  double precision NULL CHECK (location_latitude BETWEEN -90 AND 90),
    ADD COLUMN location_longitude double precision NULL CHECK (location_longitude BETWEEN -180 AND 180),
    ADD COLUMN location_name      text NULL CHECK (char_length(location_name) BETWEEN 1 AND 255),
    ADD COLUMN location_address   text NULL CHECK (char_length(location_address) BETWEEN 1 AND 255),
    ADD CONSTRAINT messages_location_pair CHECK ((location_latitude IS NULL) = (location_longitude IS NULL));

-- The kinds of file each inbox accepts from its customers (P9): all but archives by default.
ALTER TABLE inboxes
    ADD COLUMN incoming_file_kinds text[] NOT NULL DEFAULT '{image,audio,video,document}'
        CHECK (incoming_file_kinds <@ ARRAY['image', 'audio', 'video', 'document', 'archive']::text[]);

ALTER TABLE webchat_widgets ADD COLUMN allow_attachments boolean NOT NULL DEFAULT true;

-- +goose Down
ALTER TABLE webchat_widgets DROP COLUMN allow_attachments;
ALTER TABLE inboxes DROP COLUMN incoming_file_kinds;
ALTER TABLE messages
    DROP CONSTRAINT messages_location_pair,
    DROP COLUMN location_address,
    DROP COLUMN location_name,
    DROP COLUMN location_longitude,
    DROP COLUMN location_latitude;
UPDATE messages SET body = content_type
 WHERE content_type IN ('image', 'audio', 'video', 'document', 'sticker', 'location', 'contacts', 'unsupported')
   AND body = '';
DELETE FROM messages WHERE body = '';
ALTER TABLE messages DROP CONSTRAINT messages_body_check;
ALTER TABLE messages ADD CONSTRAINT messages_body_check CHECK (length(body) BETWEEN 1 AND 20000);
DROP TRIGGER attachments_deleted ON attachments;
DROP TABLE attachments;
DROP FUNCTION attachments_record_deletion();
DROP TABLE attachment_deletions;
