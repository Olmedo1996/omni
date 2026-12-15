-- Spec 0026: bulk actions over conversations. bulk_operations makes an operation idempotent
-- by its key; bulk_operation_items holds what it did to each conversation, inserted in the
-- same transaction as the change, so a retry never applies twice. RLS template of spec 0002.

-- +goose Up
CREATE TABLE bulk_operations (
    id              uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    idempotency_key text        NOT NULL CHECK (char_length(idempotency_key) BETWEEN 1 AND 100),
    actor_user_id   uuid        NOT NULL,              -- no foreign key: people leave
    action          text        NOT NULL CHECK (action IN ('resolve', 'reopen', 'assign', 'set_team', 'add_tags', 'remove_tags', 'set_priority', 'apply_macro')),
    request_hash    text        NOT NULL,              -- the same key with another body is a 409
    total           integer     NOT NULL CHECK (total BETWEEN 1 AND 100),
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, idempotency_key),
    UNIQUE (tenant_id, id)
);
CREATE INDEX bulk_operations_created ON bulk_operations (created_at);

CREATE TABLE bulk_operation_items (
    tenant_id       uuid        NOT NULL,
    operation_id    uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    outcome         text        NOT NULL CHECK (outcome IN ('changed', 'unchanged')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, operation_id, conversation_id),
    FOREIGN KEY (tenant_id, operation_id) REFERENCES bulk_operations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE bulk_operations ENABLE ROW LEVEL SECURITY;
ALTER TABLE bulk_operations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON bulk_operations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE bulk_operation_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE bulk_operation_items FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON bulk_operation_items
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE bulk_operation_items;
DROP TABLE bulk_operations;
