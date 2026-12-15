-- Spec 0024: canned replies and macros (module replies). Both are personal (owner_user_id set,
-- seen only by that person) or shared with the whole company (owner_user_id NULL).
-- macro_applications makes applying a macro idempotent. RLS template of spec 0002.

-- +goose Up
CREATE TABLE canned_replies (
    id            uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    owner_user_id uuid        NULL,                  -- NULL = shared with the company
    shortcut      text        NOT NULL CHECK (shortcut ~ '^[a-z0-9_-]{1,32}$'),
    title         text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80 AND title = btrim(title)),
    body          text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 4096),
    version       integer     NOT NULL DEFAULT 1,
    created_by    uuid        NULL,                  -- who wrote it; no foreign key, people leave
    updated_by    uuid        NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    -- A personal reply goes with the membership of its owner.
    FOREIGN KEY (tenant_id, owner_user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
-- One shortcut among the shared ones of the company, and one among the personal ones of each
-- person: two concurrent creates end with one row and one 409.
CREATE UNIQUE INDEX canned_replies_shared_shortcut ON canned_replies (tenant_id, shortcut) WHERE owner_user_id IS NULL;
CREATE UNIQUE INDEX canned_replies_personal_shortcut ON canned_replies (tenant_id, owner_user_id, shortcut) WHERE owner_user_id IS NOT NULL;

CREATE TABLE macros (
    id            uuid        PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    owner_user_id uuid        NULL,
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80 AND name = btrim(name)),
    -- The typed catalogue of spec 0024 §5.4 is checked in Go; here only its shape.
    actions       jsonb       NOT NULL CHECK (jsonb_typeof(actions) = 'array' AND jsonb_array_length(actions) BETWEEN 1 AND 10),
    version       integer     NOT NULL DEFAULT 1,
    created_by    uuid        NULL,
    updated_by    uuid        NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, owner_user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX macros_shared_name ON macros (tenant_id, lower(name)) WHERE owner_user_id IS NULL;
CREATE UNIQUE INDEX macros_personal_name ON macros (tenant_id, owner_user_id, lower(name)) WHERE owner_user_id IS NOT NULL;

-- One row per application of a macro: the same key never applies twice. Kept 30 days.
CREATE TABLE macro_applications (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    idempotency_key text        NOT NULL CHECK (char_length(idempotency_key) BETWEEN 1 AND 100),
    macro_id        uuid        NOT NULL,            -- no foreign key: the macro may be deleted later
    conversation_id uuid        NOT NULL,
    actor_user_id   uuid        NOT NULL,
    result          jsonb       NOT NULL,            -- applied or unchanged per action, never text
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, idempotency_key),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX macro_applications_created ON macro_applications (created_at);

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed', 'macro_applied'));

ALTER TABLE canned_replies ENABLE ROW LEVEL SECURITY;
ALTER TABLE canned_replies FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON canned_replies
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE macros ENABLE ROW LEVEL SECURITY;
ALTER TABLE macros FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON macros
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE macro_applications ENABLE ROW LEVEL SECURITY;
ALTER TABLE macro_applications FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON macro_applications
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DELETE FROM conversation_events WHERE kind = 'macro_applied';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed'));
DROP TABLE macro_applications;
DROP TABLE macros;
DROP TABLE canned_replies;
