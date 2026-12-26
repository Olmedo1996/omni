-- Spec 0050: the company audit log. Rows are written in the transaction of the change they
-- record and are never changed: the trigger refuses UPDATE always and DELETE unless the
-- retention purge set omni.audit_purge in its own transaction, or the company is deleted.

-- +goose Up
CREATE TABLE audit_events (
    id           uuid        PRIMARY KEY,
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    at           timestamptz NOT NULL,
    actor_type   text        NOT NULL CHECK (actor_type IN ('user', 'api_key', 'rule', 'assistant', 'system')),
    actor_id     uuid        NULL,
    actor_label  text        NOT NULL CHECK (char_length(actor_label) <= 200),
    action       text        NOT NULL CHECK (action ~ '^[a-z_]+\.[a-z_]+$'),
    target_type  text        NOT NULL CHECK (char_length(target_type) BETWEEN 1 AND 40),
    target_id    uuid        NULL,
    target_label text        NOT NULL CHECK (char_length(target_label) <= 200),
    changes      jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(changes) = 'object'),
    ip           inet        NULL,
    user_agent   text        NOT NULL DEFAULT '' CHECK (char_length(user_agent) <= 300),
    request_id   text        NOT NULL DEFAULT '' CHECK (char_length(request_id) <= 64)
);
CREATE INDEX audit_events_by_time ON audit_events (tenant_id, at DESC, id DESC);
CREATE INDEX audit_events_by_actor ON audit_events (tenant_id, actor_id, at DESC) WHERE actor_id IS NOT NULL;
CREATE INDEX audit_events_by_target ON audit_events (tenant_id, target_type, target_id, at DESC);

ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE audit_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON audit_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose StatementBegin
CREATE FUNCTION audit_events_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('omni.audit_purge', true) = 'on' THEN
        RETURN OLD;
    END IF;
    -- Deleting a company takes its log with it (the cascade runs once the company is gone).
    IF TG_OP = 'DELETE' AND NOT EXISTS (SELECT 1 FROM public.tenants WHERE id = OLD.tenant_id) THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'audit_events is append-only' USING ERRCODE = 'insufficient_privilege';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER audit_events_append_only BEFORE UPDATE OR DELETE ON audit_events
    FOR EACH ROW EXECUTE FUNCTION audit_events_append_only();
-- A TRUNCATE skips row triggers: refuse it too.
CREATE TRIGGER audit_events_no_truncate BEFORE TRUNCATE ON audit_events
    FOR EACH STATEMENT EXECUTE FUNCTION audit_events_append_only();

-- +goose Down
DROP TABLE audit_events;
DROP FUNCTION audit_events_append_only();
