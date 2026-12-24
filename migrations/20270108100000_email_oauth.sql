-- Spec 0044: mailboxes connected with Google and Microsoft (OAuth).
--
-- email_oauth_attempts: one sign-in at the provider that has started and not come back
--   yet. The state is kept as its hash; the PKCE verifier is useless without the code
--   (which only the person's browser gets) and the installation's client secret. Taken
--   once (DELETE ... RETURNING), it lasts 10 minutes and a daily job removes the expired.

-- +goose Up
CREATE TABLE email_oauth_attempts (
    state_hash bytea       PRIMARY KEY CHECK (octet_length(state_hash) = 32),
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider   text        NOT NULL CHECK (provider IN ('google', 'microsoft')),
    -- The inbox to reconnect; NULL creates a new one.
    inbox_id   uuid        NULL,
    verifier   text        NOT NULL CHECK (char_length(verifier) BETWEEN 43 AND 128),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX email_oauth_attempts_expires ON email_oauth_attempts (tenant_id, expires_at);

ALTER TABLE email_oauth_attempts ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_oauth_attempts FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON email_oauth_attempts
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE email_oauth_attempts;
