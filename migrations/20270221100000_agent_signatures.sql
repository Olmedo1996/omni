-- Spec 0080: each person's signature in each company, added below the replies they write.

-- +goose Up
CREATE TABLE agent_signatures (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    body       text        NOT NULL CHECK (char_length(body) BETWEEN 1 AND 1000),
    -- Where the composer starts with the signature on: mail inboxes, every channel or none.
    default_on text        NOT NULL DEFAULT 'email' CHECK (default_on IN ('email', 'all', 'none')),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    -- Leaving the company removes it, like agent_availability.
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);

ALTER TABLE agent_signatures ENABLE ROW LEVEL SECURITY;
ALTER TABLE agent_signatures FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON agent_signatures
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE agent_signatures;
