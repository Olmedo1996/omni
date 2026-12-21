-- Spec 0038: custom attributes of contacts and conversations, and saved views.
--
-- attribute_definitions: what a company's admins define. The key and the type never change;
--   a list keeps its options as {id, label}, and values store the option id, so renaming an
--   option leaves the values as they are.
-- contacts.custom_attributes / conversations.custom_attributes: the values, {key: value}, with
--   the JSON type of the definition. An empty value removes the key: no null and no "".
-- saved_views: filters of the inbox or of the contacts list. owner_user_id NULL is a view an
--   admin shared with the whole company.

-- +goose Up

CREATE TABLE attribute_definitions (
    id           uuid        PRIMARY KEY,              -- UUIDv7 generated in Go (ADR-0018)
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    model        text        NOT NULL CHECK (model IN ('contact', 'conversation')),
    key          text        NOT NULL CHECK (key ~ '^[a-z][a-z0-9_]{0,39}$'),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    type         text        NOT NULL CHECK (type IN ('text', 'number', 'date', 'list', 'checkbox', 'link')),
    description  text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    options      jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(options) = 'array'),
    version      integer     NOT NULL DEFAULT 1,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    CONSTRAINT attribute_definitions_key UNIQUE (tenant_id, model, key),
    CONSTRAINT attribute_definitions_options CHECK ((type = 'list') = (jsonb_array_length(options) > 0))
);

ALTER TABLE attribute_definitions ENABLE ROW LEVEL SECURITY;
ALTER TABLE attribute_definitions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON attribute_definitions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE contacts ADD COLUMN custom_attributes jsonb NOT NULL DEFAULT '{}'
    CHECK (jsonb_typeof(custom_attributes) = 'object' AND pg_column_size(custom_attributes) <= 8192);
ALTER TABLE conversations ADD COLUMN custom_attributes jsonb NOT NULL DEFAULT '{}'
    CHECK (jsonb_typeof(custom_attributes) = 'object' AND pg_column_size(custom_attributes) <= 8192);
-- Filters "is" and "set" use containment and key existence.
CREATE INDEX contacts_custom_attributes ON contacts USING gin (custom_attributes jsonb_path_ops);
CREATE INDEX conversations_custom_attributes ON conversations USING gin (custom_attributes jsonb_path_ops);

-- The history of a contact and the timeline of a conversation say which attributes changed:
-- the keys only, never the values (spec 0038 §4).
ALTER TABLE contact_events DROP CONSTRAINT contact_events_kind_check;
ALTER TABLE contact_events ADD CONSTRAINT contact_events_kind_check CHECK (kind IN (
    'created', 'updated', 'blocked', 'unblocked', 'deleted', 'restored', 'restored_by_message', 'erased',
    'merged', 'unmerged', 'attributes_changed'
));
ALTER TABLE conversation_events ADD COLUMN fields text[] NULL;
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed'));

CREATE TABLE saved_views (
    id             uuid        PRIMARY KEY,
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    owner_user_id  uuid        NULL REFERENCES users (id) ON DELETE CASCADE,
    type           text        NOT NULL CHECK (type IN ('conversation', 'contact')),
    name           text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    filter         jsonb       NOT NULL CHECK (jsonb_typeof(filter) = 'object'),
    created_by     uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX saved_views_personal_name ON saved_views (tenant_id, owner_user_id, type, lower(name))
    WHERE owner_user_id IS NOT NULL;
CREATE UNIQUE INDEX saved_views_shared_name ON saved_views (tenant_id, type, lower(name))
    WHERE owner_user_id IS NULL;

ALTER TABLE saved_views ENABLE ROW LEVEL SECURITY;
ALTER TABLE saved_views FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON saved_views
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE saved_views;
DELETE FROM conversation_events WHERE kind = 'attributes_changed';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed'));
ALTER TABLE conversation_events DROP COLUMN fields;
DELETE FROM contact_events WHERE kind = 'attributes_changed';
ALTER TABLE contact_events DROP CONSTRAINT contact_events_kind_check;
ALTER TABLE contact_events ADD CONSTRAINT contact_events_kind_check CHECK (kind IN (
    'created', 'updated', 'blocked', 'unblocked', 'deleted', 'restored', 'restored_by_message', 'erased',
    'merged', 'unmerged'
));
DROP INDEX conversations_custom_attributes;
DROP INDEX contacts_custom_attributes;
ALTER TABLE conversations DROP COLUMN custom_attributes;
ALTER TABLE contacts DROP COLUMN custom_attributes;
DROP TABLE attribute_definitions;
