-- Spec 0033: basic reports. Facts of each conversation (report_events), written by triggers
-- in the same transaction as the change, so every path (agent, rule, bulk, contact, wake)
-- records them and a retry never duplicates one (primary key per source). Daily aggregates
-- (report_daily) are recomputed per company and day by the analytics.rollup job from the
-- facts not yet rolled up, never added to, so a retry cannot skew them (spec 0033 §6).
-- RLS template of spec 0002 on the new tables.

-- +goose Up

-- The cycle of a conversation (§5.1): when it started (created or reopened), its first
-- human reply, and since when the contact waits for one. They live on the row, which every
-- write already locks.
ALTER TABLE conversations
    ADD COLUMN cycle_started_at     timestamptz NULL,
    ADD COLUMN cycle_replied_at     timestamptz NULL,
    ADD COLUMN awaiting_reply_since timestamptz NULL;

-- One fact per source: the conversation event or the message that caused it. day is the
-- calendar day of occurred_at in the company's time zone; rolled says the daily aggregates
-- include it. business_seconds is filled by the rollup job from the inbox hours (spec 0031).
CREATE TABLE report_events (
    tenant_id        uuid             NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    kind             text             NOT NULL CHECK (kind IN ('conversation_created', 'conversation_reopened',
                         'conversation_resolved', 'first_response', 'reply', 'message_received', 'message_sent')),
    source_id        uuid             NOT NULL,
    conversation_id  uuid             NOT NULL,
    inbox_id         uuid             NOT NULL,
    team_id          uuid             NULL,
    agent_id         uuid             NULL,
    started_at       timestamptz      NULL,
    occurred_at      timestamptz      NOT NULL,
    day              date             NOT NULL,
    seconds          double precision NULL CHECK (seconds >= 0),
    business_seconds double precision NULL CHECK (business_seconds >= 0),
    rolled           boolean          NOT NULL DEFAULT false,
    PRIMARY KEY (tenant_id, kind, source_id),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX report_events_occurred ON report_events (tenant_id, kind, occurred_at);
CREATE INDEX report_events_agent ON report_events (tenant_id, agent_id, kind, occurred_at) WHERE agent_id IS NOT NULL;
CREATE INDEX report_events_pending ON report_events (tenant_id, day) WHERE NOT rolled;

-- The daily aggregates: one row per company, day, dimension and metric (the fact kind).
-- dimension 'all' uses the nil uuid as dimension_id.
CREATE TABLE report_daily (
    tenant_id            uuid             NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    day                  date             NOT NULL,
    dimension            text             NOT NULL CHECK (dimension IN ('all', 'agent', 'team', 'inbox')),
    dimension_id         uuid             NOT NULL,
    metric               text             NOT NULL,
    count                bigint           NOT NULL CHECK (count >= 0),
    sum_seconds          double precision NOT NULL DEFAULT 0,
    sum_business_seconds double precision NOT NULL DEFAULT 0,
    PRIMARY KEY (tenant_id, day, dimension, dimension_id, metric)
);
CREATE INDEX report_daily_dimension ON report_daily (tenant_id, dimension, dimension_id, day);

-- One row per company and day already computed: the lock of its recomputation and when it
-- last happened («actualizado hace…»).
CREATE TABLE report_days (
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    day         date        NOT NULL,
    computed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, day)
);

ALTER TABLE report_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE report_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON report_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE report_daily ENABLE ROW LEVEL SECURITY;
ALTER TABLE report_daily FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON report_daily
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);
ALTER TABLE report_days ENABLE ROW LEVEL SECURITY;
ALTER TABLE report_days FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON report_days
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Counting messages per day of the company (§8).
CREATE INDEX messages_created ON messages (tenant_id, created_at);

-- Records one fact; a second one with the same source does nothing.
-- +goose StatementBegin
CREATE FUNCTION omni_report_fact(p_tenant uuid, p_kind text, p_source uuid, p_conversation uuid,
    p_inbox uuid, p_team uuid, p_agent uuid, p_started timestamptz, p_occurred timestamptz)
RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    zone text;
BEGIN
    SELECT t.time_zone INTO zone FROM public.tenants t WHERE t.id = p_tenant;
    INSERT INTO public.report_events (tenant_id, kind, source_id, conversation_id, inbox_id, team_id, agent_id,
        started_at, occurred_at, day, seconds)
    VALUES (p_tenant, p_kind, p_source, p_conversation, p_inbox, p_team, p_agent, p_started, p_occurred,
        (p_occurred AT TIME ZONE COALESCE(zone, 'UTC'))::date,
        CASE WHEN p_started IS NULL THEN NULL
             ELSE GREATEST(EXTRACT(EPOCH FROM p_occurred - p_started)::double precision, 0) END)
    ON CONFLICT DO NOTHING;
END;
$$;
-- +goose StatementEnd

-- A conversation is created, reopened or resolved (§5.1).
-- +goose StatementBegin
CREATE FUNCTION omni_report_on_event() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    c       public.conversations%ROWTYPE;
    resolved timestamptz;
BEGIN
    SELECT * INTO c FROM public.conversations WHERE tenant_id = NEW.tenant_id AND id = NEW.conversation_id;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF NEW.kind = 'created' THEN
        UPDATE public.conversations SET cycle_started_at = NEW.created_at, cycle_replied_at = NULL
         WHERE tenant_id = c.tenant_id AND id = c.id;
        PERFORM public.omni_report_fact(c.tenant_id, 'conversation_created', NEW.id, c.id, c.inbox_id, c.team_id,
            NULL, NULL, NEW.created_at);
    ELSIF NEW.kind = 'reopened' THEN
        SELECT max(occurred_at) INTO resolved FROM public.report_events
         WHERE tenant_id = c.tenant_id AND conversation_id = c.id AND kind = 'conversation_resolved'
           AND occurred_at <= NEW.created_at;
        UPDATE public.conversations SET cycle_started_at = NEW.created_at, cycle_replied_at = NULL
         WHERE tenant_id = c.tenant_id AND id = c.id;
        PERFORM public.omni_report_fact(c.tenant_id, 'conversation_reopened', NEW.id, c.id, c.inbox_id, c.team_id,
            c.assignee_id, resolved, NEW.created_at);
    ELSIF NEW.kind = 'resolved' THEN
        UPDATE public.conversations SET awaiting_reply_since = NULL WHERE tenant_id = c.tenant_id AND id = c.id;
        PERFORM public.omni_report_fact(c.tenant_id, 'conversation_resolved', NEW.id, c.id, c.inbox_id, c.team_id,
            c.assignee_id, COALESCE(c.cycle_started_at, c.created_at), NEW.created_at);
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER report_on_event AFTER INSERT ON conversation_events
    FOR EACH ROW WHEN (NEW.kind IN ('created', 'reopened', 'resolved'))
    EXECUTE FUNCTION omni_report_on_event();

-- A message of the contact or of a person (§5.1): rules, automatic replies, the system and
-- notes are not replies.
-- +goose StatementBegin
CREATE FUNCTION omni_report_on_message() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    c public.conversations%ROWTYPE;
BEGIN
    SELECT * INTO c FROM public.conversations WHERE tenant_id = NEW.tenant_id AND id = NEW.conversation_id;
    IF NOT FOUND THEN
        RETURN NULL;
    END IF;
    IF NEW.sender_type = 'contact' AND NEW.direction = 'incoming' THEN
        PERFORM public.omni_report_fact(c.tenant_id, 'message_received', NEW.id, c.id, c.inbox_id, c.team_id,
            c.assignee_id, NULL, NEW.created_at);
        IF c.awaiting_reply_since IS NULL THEN
            UPDATE public.conversations SET awaiting_reply_since = NEW.created_at
             WHERE tenant_id = c.tenant_id AND id = c.id;
        END IF;
    ELSIF NEW.sender_type = 'user' AND NEW.direction = 'outgoing' THEN
        PERFORM public.omni_report_fact(c.tenant_id, 'message_sent', NEW.id, c.id, c.inbox_id, c.team_id,
            NEW.sender_id, NULL, NEW.created_at);
        IF c.cycle_replied_at IS NULL THEN
            PERFORM public.omni_report_fact(c.tenant_id, 'first_response', NEW.id, c.id, c.inbox_id, c.team_id,
                NEW.sender_id, COALESCE(c.cycle_started_at, c.created_at), NEW.created_at);
        END IF;
        IF c.awaiting_reply_since IS NOT NULL THEN
            PERFORM public.omni_report_fact(c.tenant_id, 'reply', NEW.id, c.id, c.inbox_id, c.team_id,
                NEW.sender_id, c.awaiting_reply_since, NEW.created_at);
        END IF;
        IF c.cycle_replied_at IS NULL OR c.awaiting_reply_since IS NOT NULL THEN
            UPDATE public.conversations
               SET cycle_replied_at = COALESCE(cycle_replied_at, NEW.created_at), awaiting_reply_since = NULL
             WHERE tenant_id = c.tenant_id AND id = c.id;
        END IF;
    END IF;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER report_on_message AFTER INSERT ON messages
    FOR EACH ROW WHEN (NEW.kind = 'message')
    EXECUTE FUNCTION omni_report_on_message();

-- A new time zone moves every fact to its day in that zone; the aggregates are rebuilt (§5.4).
-- +goose StatementBegin
CREATE FUNCTION omni_report_on_time_zone() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE public.report_events SET day = (occurred_at AT TIME ZONE NEW.time_zone)::date, rolled = false
     WHERE tenant_id = NEW.id;
    DELETE FROM public.report_daily WHERE tenant_id = NEW.id;
    DELETE FROM public.report_days WHERE tenant_id = NEW.id;
    RETURN NULL;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER report_on_time_zone AFTER UPDATE OF time_zone ON tenants
    FOR EACH ROW WHEN (OLD.time_zone IS DISTINCT FROM NEW.time_zone)
    EXECUTE FUNCTION omni_report_on_time_zone();

-- Backfill (P8): replay the events and messages already stored, in order, with the same
-- rules as the triggers. The bandeja, equipo and agente are today's (the past ones were not
-- kept). Events go before messages at the same instant.
-- +goose StatementBegin
DO $$
DECLARE
    c        record;
    r        record;
    started  timestamptz;
    replied  timestamptz;
    awaiting timestamptz;
    resolved timestamptz;
BEGIN
    FOR c IN SELECT id, tenant_id, inbox_id, team_id, assignee_id, created_at FROM conversations LOOP
        started := c.created_at; replied := NULL; awaiting := NULL; resolved := NULL;
        FOR r IN
            SELECT 0 AS ord, e.id, e.kind, e.created_at, NULL::text AS sender_type, NULL::text AS direction,
                   NULL::uuid AS sender_id
              FROM conversation_events e
             WHERE e.tenant_id = c.tenant_id AND e.conversation_id = c.id AND e.kind IN ('created', 'reopened', 'resolved')
            UNION ALL
            SELECT 1, m.id, m.kind, m.created_at, m.sender_type, m.direction, m.sender_id
              FROM messages m
             WHERE m.tenant_id = c.tenant_id AND m.conversation_id = c.id AND m.kind = 'message'
            ORDER BY 4, 1, 2
        LOOP
            IF r.ord = 0 THEN
                IF r.kind = 'created' THEN
                    started := r.created_at; replied := NULL;
                    PERFORM omni_report_fact(c.tenant_id, 'conversation_created', r.id, c.id, c.inbox_id, c.team_id,
                        NULL, NULL, r.created_at);
                ELSIF r.kind = 'reopened' THEN
                    PERFORM omni_report_fact(c.tenant_id, 'conversation_reopened', r.id, c.id, c.inbox_id, c.team_id,
                        c.assignee_id, resolved, r.created_at);
                    started := r.created_at; replied := NULL;
                ELSE
                    PERFORM omni_report_fact(c.tenant_id, 'conversation_resolved', r.id, c.id, c.inbox_id, c.team_id,
                        c.assignee_id, started, r.created_at);
                    resolved := r.created_at; awaiting := NULL;
                END IF;
            ELSIF r.sender_type = 'contact' AND r.direction = 'incoming' THEN
                PERFORM omni_report_fact(c.tenant_id, 'message_received', r.id, c.id, c.inbox_id, c.team_id,
                    c.assignee_id, NULL, r.created_at);
                awaiting := COALESCE(awaiting, r.created_at);
            ELSIF r.sender_type = 'user' AND r.direction = 'outgoing' THEN
                PERFORM omni_report_fact(c.tenant_id, 'message_sent', r.id, c.id, c.inbox_id, c.team_id,
                    r.sender_id, NULL, r.created_at);
                IF replied IS NULL THEN
                    PERFORM omni_report_fact(c.tenant_id, 'first_response', r.id, c.id, c.inbox_id, c.team_id,
                        r.sender_id, started, r.created_at);
                    replied := r.created_at;
                END IF;
                IF awaiting IS NOT NULL THEN
                    PERFORM omni_report_fact(c.tenant_id, 'reply', r.id, c.id, c.inbox_id, c.team_id,
                        r.sender_id, awaiting, r.created_at);
                    awaiting := NULL;
                END IF;
            END IF;
        END LOOP;
        UPDATE conversations SET cycle_started_at = started, cycle_replied_at = replied, awaiting_reply_since = awaiting
         WHERE tenant_id = c.tenant_id AND id = c.id;
    END LOOP;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER report_on_time_zone ON tenants;
DROP FUNCTION omni_report_on_time_zone();
DROP TRIGGER report_on_message ON messages;
DROP FUNCTION omni_report_on_message();
DROP TRIGGER report_on_event ON conversation_events;
DROP FUNCTION omni_report_on_event();
DROP FUNCTION omni_report_fact(uuid, text, uuid, uuid, uuid, uuid, uuid, timestamptz, timestamptz);
DROP INDEX messages_created;
DROP TABLE report_days;
DROP TABLE report_daily;
DROP TABLE report_events;
ALTER TABLE conversations DROP COLUMN awaiting_reply_since, DROP COLUMN cycle_replied_at, DROP COLUMN cycle_started_at;
