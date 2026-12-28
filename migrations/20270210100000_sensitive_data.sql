-- Spec 0066: hide sensitive data. privacy_settings holds, per company, the built-in rules
-- that are on and the company's own rules (name and RE2 pattern). Without a row only the
-- card rule is on. messages.redactions lists the kinds of data hidden in a message, never
-- the data.

-- +goose Up
CREATE TABLE privacy_settings (
    tenant_id  uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    rules      text[]      NOT NULL DEFAULT '{card}'
        CHECK (rules <@ ARRAY['card', 'secret', 'ar_tax_id', 'ar_bank_account', 'br_tax_id']::text[]),
    custom     jsonb       NOT NULL DEFAULT '[]'
        CHECK (jsonb_typeof(custom) = 'array' AND jsonb_array_length(custom) <= 10),
    version    integer     NOT NULL DEFAULT 1,
    updated_by uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE privacy_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE privacy_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON privacy_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE messages ADD COLUMN redactions text[] NOT NULL DEFAULT '{}'
    CHECK (cardinality(redactions) <= 20);

-- +goose Down
ALTER TABLE messages DROP COLUMN redactions;
DROP TABLE privacy_settings;
