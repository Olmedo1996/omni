-- +goose Up
-- Spec 0063: the visual flow builder. A flow keeps its draft graph and its published
-- versions (never changed); a run is one conversation walking one version. The conversation
-- a flow attends waits as pending without an owner, as with the AI assistant (spec 0048).

CREATE TABLE flows (
    id                   uuid        PRIMARY KEY,
    tenant_id            uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name                 text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description          text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    draft                jsonb       NOT NULL,
    version              integer     NOT NULL DEFAULT 1,
    published_version_id uuid        NULL,
    archived_at          timestamptz NULL,
    created_by           uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
CREATE INDEX flows_by_name ON flows (tenant_id, archived_at, name);
ALTER TABLE flows ENABLE ROW LEVEL SECURITY;
ALTER TABLE flows FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON flows
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- A published graph. Rows are only added; a run keeps the one it started with.
CREATE TABLE flow_versions (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    flow_id      uuid        NOT NULL,
    number       integer     NOT NULL CHECK (number >= 1),
    name         text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    graph        jsonb       NOT NULL,
    published_by uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, flow_id, number),
    FOREIGN KEY (tenant_id, flow_id) REFERENCES flows (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE flow_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE flow_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON flow_versions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE flows ADD FOREIGN KEY (tenant_id, published_version_id)
    REFERENCES flow_versions (tenant_id, id) ON DELETE SET NULL (published_version_id);

-- One conversation walking one version. node_id is the block it is at; while it waits for
-- the contact or a time, wait_until says until when (NULL: no time limit).
CREATE TABLE flow_runs (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    flow_id         uuid        NOT NULL,
    version_id      uuid        NOT NULL,
    conversation_id uuid        NOT NULL,
    state           text        NOT NULL DEFAULT 'active'
                    CHECK (state IN ('active', 'completed', 'handed_off', 'stopped', 'failed')),
    node_id         text        NOT NULL CHECK (char_length(node_id) BETWEEN 1 AND 64),
    waiting         boolean     NOT NULL DEFAULT false,
    retries         smallint    NOT NULL DEFAULT 0 CHECK (retries >= 0),
    wait_until      timestamptz NULL,
    -- The last message of the contact the run already read: an answer is a newer one.
    read_seq        bigint      NOT NULL DEFAULT 0,
    steps           integer     NOT NULL DEFAULT 0,
    answers         jsonb       NOT NULL DEFAULT '{}'::jsonb,
    reason          text        NULL CHECK (reason IS NULL OR char_length(reason) <= 40),
    started_at      timestamptz NOT NULL DEFAULT now(),
    ended_at        timestamptz NULL,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, flow_id) REFERENCES flows (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, version_id) REFERENCES flow_versions (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT flow_runs_ended CHECK ((state = 'active') = (ended_at IS NULL))
);
-- One active run per conversation: two rules that start a flow at once leave one.
CREATE UNIQUE INDEX flow_runs_one_active ON flow_runs (tenant_id, conversation_id) WHERE state = 'active';
CREATE INDEX flow_runs_due ON flow_runs (wait_until) WHERE state = 'active' AND wait_until IS NOT NULL;
CREATE INDEX flow_runs_by_flow ON flow_runs (tenant_id, flow_id, state);
ALTER TABLE flow_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE flow_runs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON flow_runs
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The conversation a flow attends: which run, with the flow's name, and since when.
ALTER TABLE conversations ADD COLUMN flow_run_id uuid NULL;
ALTER TABLE conversations ADD COLUMN flow_name text NULL;
ALTER TABLE conversations ADD COLUMN flow_since timestamptz NULL;
ALTER TABLE conversations ADD CONSTRAINT conversations_flow_check
    CHECK ((flow_since IS NULL) = (flow_run_id IS NULL) AND (flow_since IS NULL) = (flow_name IS NULL)
           AND (flow_since IS NULL OR (status = 'pending' AND assignee_id IS NULL AND assistant_since IS NULL)));

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped',
                      'completed', 'handoff', 'assistant', 'failed', 'loop', 'closed', 'assigned'));

-- +goose Down
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised'));
ALTER TABLE conversations DROP CONSTRAINT conversations_flow_check;
ALTER TABLE conversations DROP COLUMN flow_since, DROP COLUMN flow_name, DROP COLUMN flow_run_id;
DROP TABLE flow_runs;
ALTER TABLE flows DROP COLUMN published_version_id;
DROP TABLE flow_versions;
DROP TABLE flows;
