-- Spec 0069 part 3: the agent's browser records a WhatsApp call (both voices mixed) and sends it
-- in parts while the call lasts; when it ends omni joins them into one audio, which goes to the
-- conversation as a note, and the AI may transcribe it. A call keeps whether its inbox recorded
-- calls when it was answered, and how its recording stands; the parts wait here until joined.

-- +goose Up
ALTER TABLE calls ADD COLUMN record boolean NOT NULL DEFAULT false;
ALTER TABLE calls ADD COLUMN recording_state text NULL
    CHECK (recording_state IN ('recording', 'finishing', 'done', 'empty', 'failed'));
ALTER TABLE calls ADD COLUMN recording_type text NULL CHECK (recording_type IN ('audio/webm', 'audio/ogg'));
ALTER TABLE calls ADD COLUMN recording_bytes bigint NOT NULL DEFAULT 0 CHECK (recording_bytes >= 0);
-- The sweep finds the recordings of calls that ended while their tab was closed.
CREATE INDEX calls_recording_open ON calls (tenant_id, ended_at) WHERE recording_state IN ('recording', 'finishing');

CREATE TABLE call_recording_parts (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    call_id    uuid        NOT NULL,
    n          integer     NOT NULL CHECK (n >= 0 AND n < 10000),
    data       bytea       NOT NULL CHECK (octet_length(data) BETWEEN 1 AND 1048576),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, call_id, n),
    FOREIGN KEY (tenant_id, call_id) REFERENCES calls (tenant_id, id) ON DELETE CASCADE
);
ALTER TABLE call_recording_parts ENABLE ROW LEVEL SECURITY;
ALTER TABLE call_recording_parts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON call_recording_parts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE call_recording_parts;
DROP INDEX calls_recording_open;
ALTER TABLE calls DROP COLUMN recording_bytes;
ALTER TABLE calls DROP COLUMN recording_type;
ALTER TABLE calls DROP COLUMN recording_state;
ALTER TABLE calls DROP COLUMN record;
