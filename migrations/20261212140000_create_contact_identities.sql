-- Spec 0007: the identity of a contact on a channel connection (a WhatsApp number, a Telegram
-- chat…). It lives apart from the contacts tables because it points to channel_connections
-- (spec 0008), whose migration must run first. Same RLS template as the rest (spec 0002).
-- An identity is only created by message ingestion and never moves to another contact
-- silently; the only operation that moves identities is the merge of spec 0025.

-- +goose Up
CREATE TABLE contact_identities (
    id            uuid        PRIMARY KEY,              -- UUIDv7 generated in Go (ADR-0018)
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_id    uuid        NOT NULL,
    connection_id uuid        NOT NULL,
    external_id   text        NOT NULL CHECK (char_length(external_id) BETWEEN 1 AND 255),
    created_at    timestamptz NOT NULL DEFAULT now(),
    -- The arbiter of "who is this sender": two messages of the same sender on the same
    -- connection resolve to the same row, whatever the concurrency.
    UNIQUE (tenant_id, connection_id, external_id),
    -- Composite keys: a contact and a connection of another company cannot be referenced.
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id) ON DELETE RESTRICT
);
CREATE INDEX contact_identities_by_contact ON contact_identities (tenant_id, contact_id);

ALTER TABLE contact_identities ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_identities FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_identities
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE contact_identities;
