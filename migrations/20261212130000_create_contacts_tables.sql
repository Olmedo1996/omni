-- Spec 0007: contacts, their notes and their change history. Contact identities per channel
-- connection come in a later migration (they reference channel_connections, spec 0008).
-- Every table follows the RLS template of spec 0002. UUIDv7 ids are generated in Go
-- (ADR-0018). omni_app gets privileges through the default privileges of spec 0002, and
-- contact_events is then made append-only.
--
-- Normalised on purpose: email is stored lower-case ASCII and phone in E.164, so the
-- partial unique indexes below really make "one contact per email and phone in a company".

-- +goose Up

CREATE TABLE contacts (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name         text        NULL,
    email        text        NULL,
    phone        text        NULL,
    version      integer     NOT NULL DEFAULT 1,      -- optimistic concurrency (ADR-0022)
    blocked_at   timestamptz NULL,
    blocked_by   uuid        NULL REFERENCES users (id) ON DELETE RESTRICT,
    block_reason text        NULL,
    deleted_at   timestamptz NULL,                    -- soft delete: the data stays
    deleted_by   uuid        NULL REFERENCES users (id) ON DELETE RESTRICT,
    erased_at    timestamptz NULL,                    -- personal data removed, irreversible
    created_by   uuid        NULL REFERENCES users (id) ON DELETE RESTRICT, -- NULL: ingest
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),                           -- for composite foreign keys
    CONSTRAINT contacts_name_length CHECK (name IS NULL OR char_length(name) BETWEEN 1 AND 200),
    -- Printable ASCII with no spaces and already lower-case: Go and PostgreSQL then
    -- normalise the same way (spec 0007 §5.2).
    CONSTRAINT contacts_email_format CHECK (
        email IS NULL OR (email = lower(email) AND char_length(email) <= 254 AND email ~ '^[!-~]+$')
    ),
    CONSTRAINT contacts_phone_e164 CHECK (phone IS NULL OR phone ~ '^\+[1-9][0-9]{1,14}$'),
    CONSTRAINT contacts_block_reason CHECK (
        block_reason IS NULL OR (blocked_at IS NOT NULL AND char_length(block_reason) <= 500)
    ),
    CONSTRAINT contacts_blocked_has_author CHECK ((blocked_at IS NULL) = (blocked_by IS NULL)),
    -- An erased contact keeps only its id: no data, not blocked, and it is deleted.
    CONSTRAINT contacts_erased_is_empty CHECK (
        erased_at IS NULL OR (
            name IS NULL AND email IS NULL AND phone IS NULL
            AND blocked_at IS NULL AND deleted_at IS NOT NULL
        )
    )
);
-- At most one contact per email and per phone in a company (deleted ones keep theirs).
CREATE UNIQUE INDEX contacts_unique_email ON contacts (tenant_id, email) WHERE email IS NOT NULL;
CREATE UNIQUE INDEX contacts_unique_phone ON contacts (tenant_id, phone) WHERE phone IS NOT NULL;
-- Keyset listing: contacts without a name go last and "C" collation sorts the same in Go and PostgreSQL.
CREATE INDEX contacts_by_name ON contacts (tenant_id, (name IS NULL), (lower(name) COLLATE "C"), id)
  WHERE deleted_at IS NULL;
CREATE INDEX contacts_by_created ON contacts (tenant_id, created_at DESC, id) WHERE deleted_at IS NULL;
CREATE INDEX contacts_deleted ON contacts (tenant_id, deleted_at DESC, id) WHERE deleted_at IS NOT NULL;
-- No trigram indexes: "contains" search is LIKE '%…%', and under row level security the
-- planner may not use an index for an operator that is not leakproof (textlike is not), so
-- a GIN index would cost writes and never be used. The search filters the rows of the
-- company that the tenant_id indexes above already narrow (measured in list_integration_test).

ALTER TABLE contacts ENABLE ROW LEVEL SECURITY;
ALTER TABLE contacts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contacts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE contact_notes (
    id             uuid        PRIMARY KEY,
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_id     uuid        NOT NULL,
    author_user_id uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    body           text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 5000),
    edited_at      timestamptz NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id)
);
CREATE INDEX contact_notes_by_contact ON contact_notes (tenant_id, contact_id, created_at DESC, id);

ALTER TABLE contact_notes ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_notes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_notes
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Change history of a contact. fields holds field NAMES only, never values (no personal
-- data copied). Append-only for the application user.
CREATE TABLE contact_events (
    id            uuid        PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_id    uuid        NOT NULL,
    kind          text        NOT NULL CHECK (kind IN (
        'created', 'updated', 'blocked', 'unblocked', 'deleted', 'restored', 'restored_by_message', 'erased'
    )),
    fields        text[]      NULL,
    actor_user_id uuid        NULL REFERENCES users (id) ON DELETE RESTRICT, -- NULL: the system
    created_at    timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id)
);
CREATE INDEX contact_events_by_contact ON contact_events (tenant_id, contact_id, created_at DESC, id);

ALTER TABLE contact_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
REVOKE UPDATE, DELETE ON contact_events FROM omni_app;

-- +goose Down
DROP TABLE contact_events;
DROP TABLE contact_notes;
DROP TABLE contacts;
