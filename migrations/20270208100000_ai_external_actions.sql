-- Spec 0064 PR3: the external actions of the AI assistant (calls to the company's systems)
-- and the customer's yes before one that changes something.

-- +goose Up
CREATE TABLE ai_actions (
    id            uuid        PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name          text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    description   text        NOT NULL CHECK (char_length(description) BETWEEN 1 AND 500),
    method        text        NOT NULL CHECK (method IN ('GET', 'POST')),
    url           text        NOT NULL CHECK (char_length(url) BETWEEN 1 AND 2048),
    auth_kind     text        NOT NULL DEFAULT 'none' CHECK (auth_kind IN ('none', 'bearer', 'header', 'basic')),
    auth_header   text        NOT NULL DEFAULT '' CHECK (char_length(auth_header) <= 64),
    auth_sealed   bytea       NULL,          -- the credential, sealed with the company's keyring
    auth_key_id   smallint    NULL,
    headers       jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(headers) = 'array' AND pg_column_size(headers) <= 16384),
    params        jsonb       NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(params) = 'array' AND pg_column_size(params) <= 16384),
    identity      text        NOT NULL DEFAULT 'none' CHECK (identity IN ('none', 'phone', 'identifier')),
    body          text        NOT NULL DEFAULT '' CHECK (char_length(body) <= 4000),
    fields        text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(fields) <= 20),
    secret_sealed bytea       NOT NULL,      -- the signing secret, sealed
    secret_key_id smallint    NOT NULL,
    enabled       boolean     NOT NULL DEFAULT true,
    last_called_at timestamptz NULL,
    last_status   text        NOT NULL DEFAULT '' CHECK (char_length(last_status) <= 32),
    version       integer     NOT NULL DEFAULT 1,
    created_by    uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_by    uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name),
    CONSTRAINT ai_actions_credential CHECK ((auth_sealed IS NULL) = (auth_key_id IS NULL))
);

-- One question for the customer's yes waits per conversation at a time.
CREATE TABLE ai_action_confirmations (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    action_id       uuid        NOT NULL,
    input           jsonb       NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(input) = 'object' AND pg_column_size(input) <= 16384),
    asked_seq       bigint      NOT NULL,    -- the customer message the question answered
    state           text        NOT NULL DEFAULT 'pending'
                                CHECK (state IN ('pending', 'confirmed', 'declined', 'expired', 'cancelled')),
    created_at      timestamptz NOT NULL DEFAULT now(),
    decided_at      timestamptz NULL,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, action_id) REFERENCES ai_actions (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT ai_action_confirmations_decided CHECK ((state = 'pending') = (decided_at IS NULL))
);
CREATE UNIQUE INDEX ai_action_confirmations_one_pending ON ai_action_confirmations (tenant_id, conversation_id)
  WHERE state = 'pending';
CREATE INDEX ai_action_confirmations_action ON ai_action_confirmations (tenant_id, action_id);

ALTER TABLE ai_actions ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_actions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_actions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE ai_action_confirmations ENABLE ROW LEVEL SECURITY;
ALTER TABLE ai_action_confirmations FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON ai_action_confirmations
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The timeline says what came of a call; a handoff after two failed calls has its reason.
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped',
                      'completed', 'handoff', 'assistant', 'failed', 'loop', 'closed', 'assigned',
                      'team', 'resolved_by_customer', 'refused',
                      'done', 'confirmed', 'unconfirmed', 'action_failed'));

-- +goose Down
DELETE FROM conversation_events WHERE reason IN ('done', 'confirmed', 'unconfirmed', 'action_failed')
   OR (kind = 'assistant_action' AND reason = 'failed');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution',
                      'window_closed', 'undeliverable', '1', '2', '3', '4', '5',
                      'no_answer', 'asked_human', 'reply_limit', 'ai_unavailable', 'no_text',
                      'agent_replied', 'stopped',
                      'completed', 'handoff', 'assistant', 'failed', 'loop', 'closed', 'assigned',
                      'team', 'resolved_by_customer', 'refused'));
DROP TABLE ai_action_confirmations;
DROP TABLE ai_actions;
