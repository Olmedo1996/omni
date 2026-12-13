-- Spec 0011: conversations (module conversations), their timeline and the read position of
-- each person. RLS template of spec 0002 on all three tables.
--
-- The central invariant (ADR-0029): at most one ACTIVE conversation per (inbox, contact).
-- The partial unique index is what guarantees it; the code only has to lose gracefully.

-- +goose Up
-- Visible per-company number (#1, #2…) without gaps: one counter row per company, bumped in
-- the same transaction that creates the conversation (a rollback gives the number back).
CREATE TABLE conversation_counters (
    tenant_id uuid   PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    last      bigint NOT NULL DEFAULT 0
);

CREATE TABLE conversations (
    id               uuid        PRIMARY KEY,           -- UUIDv7 generated in Go (ADR-0018)
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    number           bigint      NOT NULL,              -- visible number, unique per company
    inbox_id         uuid        NOT NULL,
    contact_id       uuid        NOT NULL,
    status           text        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'pending', 'snoozed', 'resolved')),
    last_seq         bigint      NOT NULL DEFAULT 0,    -- last message position (ADR-0021; spec 0012 bumps it)
    last_incoming_seq bigint     NOT NULL DEFAULT 0,    -- position of the last message of the contact
    version          integer     NOT NULL DEFAULT 1,    -- optimistic concurrency (ADR-0022)
    last_activity_at timestamptz NOT NULL DEFAULT now(),
    resolved_at      timestamptz NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),                              -- target of composite foreign keys
    UNIQUE (tenant_id, number),
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id),
    CONSTRAINT conversations_resolved CHECK ((status = 'resolved') = (resolved_at IS NOT NULL))
);
-- ADR-0029: one active conversation per contact and inbox.
CREATE UNIQUE INDEX conversations_one_active ON conversations (inbox_id, contact_id)
  WHERE status IN ('open', 'pending', 'snoozed');
-- Lists: by inbox and status, newest activity first.
CREATE INDEX conversations_inbox_activity ON conversations (tenant_id, inbox_id, status, last_activity_at DESC, id DESC);
CREATE INDEX conversations_contact ON conversations (tenant_id, contact_id, created_at DESC);

CREATE TABLE conversation_events (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    kind            text        NOT NULL CHECK (kind IN ('created', 'reopened', 'resolved')),
    actor_type      text        NOT NULL CHECK (actor_type IN ('contact', 'user', 'system')),
    actor_id        uuid        NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX conversation_events_by_conversation ON conversation_events (tenant_id, conversation_id, created_at, id);

CREATE TABLE conversation_reads (
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    user_id         uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    last_seen_seq   bigint      NOT NULL CHECK (last_seen_seq >= 0),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (conversation_id, user_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE conversation_counters ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_counters FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversation_counters
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE conversation_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversation_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE conversation_reads ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_reads FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversation_reads
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE conversation_reads;
DROP TABLE conversation_events;
DROP TABLE conversations;
DROP TABLE conversation_counters;
