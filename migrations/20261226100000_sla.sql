-- Spec 0034: SLA policies of a company and their application to conversations.
--
-- A policy has up to three targets in seconds. Applying one copies its targets onto the
-- conversation (conversation_slas): editing the policy later changes nothing already applied.
-- One row is one cycle of a conversation (§15 P4): resolving ends it and reopening starts a new
-- row with the same targets. Triggers on conversations keep the row up to date in the same
-- transaction as the change (§6): they mark it to be evaluated, record the waits of the
-- contact (next response) and the pauses (pending and snoozed stop the resolution clock,
-- §15 P5). The deadlines, with business hours, are computed in Go by the sla.check job.

-- +goose Up
CREATE TABLE sla_policies (
    id                     uuid        PRIMARY KEY,
    tenant_id              uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name                   citext      NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    description            text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 500),
    first_response_seconds integer     NULL CHECK (first_response_seconds BETWEEN 60 AND 2592000),
    next_response_seconds  integer     NULL CHECK (next_response_seconds BETWEEN 60 AND 2592000),
    resolution_seconds     integer     NULL CHECK (resolution_seconds BETWEEN 60 AND 2592000),
    business_hours         boolean     NOT NULL DEFAULT false,
    version                integer     NOT NULL DEFAULT 1 CHECK (version >= 1),
    archived_at            timestamptz NULL,
    created_by             uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, name),
    CHECK (num_nonnulls(first_response_seconds, next_response_seconds, resolution_seconds) >= 1)
);
CREATE INDEX sla_policies_list ON sla_policies (tenant_id, name);

-- One cycle of a policy applied to a conversation. The targets are a copy. started_at is when
-- the clocks of the cycle start: the application or the reopening. ended_at and end_reason
-- close it: resolved, removed (by a person) or replaced (by another policy). The *_due_at and
-- *_status columns are what the job computed last; next_check_at is the nearest deadline still
-- running, and dirty says something changed since.
CREATE TABLE conversation_slas (
    id                     uuid        PRIMARY KEY,
    tenant_id              uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id        uuid        NOT NULL,
    policy_id              uuid        NOT NULL,
    policy_name            text        NOT NULL,
    first_response_seconds integer     NULL,
    next_response_seconds  integer     NULL,
    resolution_seconds     integer     NULL,
    business_hours         boolean     NOT NULL,
    inbox_id               uuid        NOT NULL,
    started_at             timestamptz NOT NULL,
    applied_by_type        text        NOT NULL CHECK (applied_by_type IN ('user', 'automation', 'system')),
    applied_by_id          uuid        NULL,
    ended_at               timestamptz NULL,
    end_reason             text        NULL CHECK (end_reason IN ('resolved', 'removed', 'replaced')),
    first_response_due_at  timestamptz NULL,
    first_response_status  text        NULL CHECK (first_response_status IN ('running', 'hit', 'missed')),
    next_response_due_at   timestamptz NULL,
    next_response_status   text        NULL CHECK (next_response_status IN ('running', 'hit', 'missed')),
    resolution_due_at      timestamptz NULL,
    resolution_status      text        NULL CHECK (resolution_status IN ('running', 'paused', 'hit', 'missed')),
    outcome                text        NULL CHECK (outcome IN ('hit', 'missed')),
    dirty                  boolean     NOT NULL DEFAULT true,
    next_check_at          timestamptz NULL,
    evaluated_at           timestamptz NULL,
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, policy_id) REFERENCES sla_policies (tenant_id, id),
    CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);
-- At most one running SLA per conversation (§5.1).
CREATE UNIQUE INDEX conversation_slas_active ON conversation_slas (tenant_id, conversation_id) WHERE ended_at IS NULL;
-- What the job takes: changed rows, and rows whose nearest deadline has come.
CREATE INDEX conversation_slas_dirty ON conversation_slas (tenant_id) WHERE dirty;
CREATE INDEX conversation_slas_due ON conversation_slas (tenant_id, next_check_at) WHERE next_check_at IS NOT NULL;
CREATE INDEX conversation_slas_conversation ON conversation_slas (tenant_id, conversation_id, started_at DESC);
CREATE INDEX conversation_slas_report ON conversation_slas (tenant_id, started_at);

-- A wait of the contact after a human reply (next response, §5.4): from the first message
-- without an answer to the reply.
CREATE TABLE sla_waits (
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_sla_id uuid       NOT NULL,
    started_at         timestamptz NOT NULL,
    ended_at           timestamptz NULL,
    PRIMARY KEY (tenant_id, conversation_sla_id, started_at),
    FOREIGN KEY (tenant_id, conversation_sla_id) REFERENCES conversation_slas (tenant_id, id) ON DELETE CASCADE
);

-- A time the conversation was pending or snoozed: the resolution clock stops (§15 P5).
CREATE TABLE sla_pauses (
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_sla_id uuid       NOT NULL,
    started_at         timestamptz NOT NULL,
    ended_at           timestamptz NULL,
    PRIMARY KEY (tenant_id, conversation_sla_id, started_at),
    FOREIGN KEY (tenant_id, conversation_sla_id) REFERENCES conversation_slas (tenant_id, id) ON DELETE CASCADE
);

-- A missed target: once per cycle and kind, and for next response once per wait (§5.6). The
-- dimensions are copied as they were when it was missed, for the report.
CREATE TABLE sla_misses (
    tenant_id           uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_sla_id uuid        NOT NULL,
    kind                text        NOT NULL CHECK (kind IN ('first_response', 'next_response', 'resolution')),
    wait_started_at     timestamptz NOT NULL DEFAULT '-infinity',
    conversation_id     uuid        NOT NULL,
    policy_id           uuid        NOT NULL,
    inbox_id            uuid        NOT NULL,
    team_id             uuid        NULL,
    assignee_id         uuid        NULL,
    due_at              timestamptz NOT NULL,
    missed_at           timestamptz NOT NULL,
    recorded_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, conversation_sla_id, kind, wait_started_at),
    FOREIGN KEY (tenant_id, conversation_sla_id) REFERENCES conversation_slas (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX sla_misses_report ON sla_misses (tenant_id, missed_at);

ALTER TABLE sla_policies ENABLE ROW LEVEL SECURITY;
ALTER TABLE sla_policies FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sla_policies
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE conversation_slas ENABLE ROW LEVEL SECURITY;
ALTER TABLE conversation_slas FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON conversation_slas
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE sla_waits ENABLE ROW LEVEL SECURITY;
ALTER TABLE sla_waits FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sla_waits
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE sla_pauses ENABLE ROW LEVEL SECURITY;
ALTER TABLE sla_pauses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sla_pauses
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE sla_misses ENABLE ROW LEVEL SECURITY;
ALTER TABLE sla_misses FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON sla_misses
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The timeline names what happened to the SLA, and a missed target is a notice (spec 0030).
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed'));
-- An sla_missed event names the policy in target_id and the target in reason.
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost', 'first_response', 'next_response', 'resolution'));
ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed'));
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed'));
-- A rule can react to a missed target (§15 P7).
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened', 'sla_missed'));

-- Keeps the running SLA of a conversation in step with it (§6), in the transaction of the
-- change. Function bodies name their tables with the schema (PG17+ builds indexes and runs
-- some maintenance with an empty search_path).
-- +goose StatementBegin
CREATE FUNCTION omni_sla_on_conversation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    s public.conversation_slas%ROWTYPE;
    last public.conversation_slas%ROWTYPE;
    paused_old boolean := OLD.status IN ('pending', 'snoozed');
    paused_new boolean := NEW.status IN ('pending', 'snoozed');
BEGIN
    SELECT * INTO s FROM public.conversation_slas
     WHERE tenant_id = NEW.tenant_id AND conversation_id = NEW.id AND ended_at IS NULL
       FOR UPDATE;
    IF NOT FOUND THEN
        -- Reopening a conversation whose SLA ended with the resolution starts the same policy
        -- again, with the same targets, from the reopening (§15 P4).
        IF OLD.status = 'resolved' AND NEW.status <> 'resolved' THEN
            SELECT * INTO last FROM public.conversation_slas
             WHERE tenant_id = NEW.tenant_id AND conversation_id = NEW.id
             ORDER BY started_at DESC LIMIT 1;
            IF FOUND AND last.end_reason = 'resolved' THEN
                INSERT INTO public.conversation_slas (id, tenant_id, conversation_id, policy_id, policy_name,
                    first_response_seconds, next_response_seconds, resolution_seconds, business_hours, inbox_id,
                    started_at, applied_by_type)
                VALUES (gen_random_uuid(), NEW.tenant_id, NEW.id, last.policy_id, last.policy_name,
                    last.first_response_seconds, last.next_response_seconds, last.resolution_seconds,
                    last.business_hours, NEW.inbox_id, now(), 'system');
            END IF;
        END IF;
        RETURN NULL;
    END IF;

    IF NEW.status = 'resolved' AND OLD.status <> 'resolved' THEN
        UPDATE public.sla_pauses SET ended_at = now()
         WHERE tenant_id = s.tenant_id AND conversation_sla_id = s.id AND ended_at IS NULL;
        UPDATE public.sla_waits SET ended_at = now()
         WHERE tenant_id = s.tenant_id AND conversation_sla_id = s.id AND ended_at IS NULL;
        UPDATE public.conversation_slas SET ended_at = now(), end_reason = 'resolved', dirty = true
         WHERE tenant_id = s.tenant_id AND id = s.id;
        RETURN NULL;
    END IF;

    IF paused_new AND NOT paused_old THEN
        INSERT INTO public.sla_pauses (tenant_id, conversation_sla_id, started_at)
        VALUES (s.tenant_id, s.id, now()) ON CONFLICT DO NOTHING;
    ELSIF paused_old AND NOT paused_new THEN
        UPDATE public.sla_pauses SET ended_at = now()
         WHERE tenant_id = s.tenant_id AND conversation_sla_id = s.id AND ended_at IS NULL;
    END IF;

    -- The contact waits after a human reply: a new wait. A reply ends it.
    IF s.next_response_seconds IS NOT NULL THEN
        IF NEW.awaiting_reply_since IS NOT NULL AND OLD.awaiting_reply_since IS NULL
           AND NEW.cycle_replied_at IS NOT NULL AND NEW.awaiting_reply_since >= s.started_at THEN
            INSERT INTO public.sla_waits (tenant_id, conversation_sla_id, started_at)
            VALUES (s.tenant_id, s.id, NEW.awaiting_reply_since) ON CONFLICT DO NOTHING;
        ELSIF NEW.awaiting_reply_since IS NULL AND OLD.awaiting_reply_since IS NOT NULL THEN
            UPDATE public.sla_waits SET ended_at = now()
             WHERE tenant_id = s.tenant_id AND conversation_sla_id = s.id AND ended_at IS NULL;
        END IF;
    END IF;

    UPDATE public.conversation_slas SET dirty = true WHERE tenant_id = s.tenant_id AND id = s.id AND NOT dirty;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER sla_on_conversation AFTER UPDATE OF status, cycle_started_at, cycle_replied_at, awaiting_reply_since
    ON conversations FOR EACH ROW
    WHEN (OLD.status IS DISTINCT FROM NEW.status OR OLD.cycle_started_at IS DISTINCT FROM NEW.cycle_started_at
          OR OLD.cycle_replied_at IS DISTINCT FROM NEW.cycle_replied_at
          OR OLD.awaiting_reply_since IS DISTINCT FROM NEW.awaiting_reply_since)
    EXECUTE FUNCTION omni_sla_on_conversation();

-- +goose Down
DROP TRIGGER sla_on_conversation ON conversations;
DROP FUNCTION omni_sla_on_conversation();
DELETE FROM automation_rules WHERE event = 'sla_missed';
ALTER TABLE automation_rules DROP CONSTRAINT automation_rules_event_check;
ALTER TABLE automation_rules ADD CONSTRAINT automation_rules_event_check
    CHECK (event IN ('conversation_created', 'message_received', 'conversation_assigned',
                     'conversation_resolved', 'conversation_reopened'));
DELETE FROM notification_preferences WHERE reason = 'sla_missed';
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention'));
DELETE FROM notifications WHERE reason = 'sla_missed';
ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention'));
DELETE FROM conversation_events WHERE kind IN ('sla_applied', 'sla_removed', 'sla_missed');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_reason_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_reason_check
    CHECK (reason IN ('owner_unavailable', 'access_lost'));
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied'));
DROP TABLE sla_misses;
DROP TABLE sla_pauses;
DROP TABLE sla_waits;
DROP TABLE conversation_slas;
DROP TABLE sla_policies;
