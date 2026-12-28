-- Spec 0066 §4.6: a review of the history with the rules a company has on. One runs at a time
-- per company; it moves through the stored messages, receipts and AI readings in batches and
-- keeps where it is (stage and cursor), so a stop goes on from there.

-- +goose Up
CREATE TABLE privacy_reviews (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    status          text        NOT NULL CHECK (status IN ('running', 'done', 'failed')),
    stage           text        NOT NULL CHECK (stage IN ('messages', 'receipts', 'readings', 'done')),
    cursor_id       uuid        NULL,
    scanned         integer     NOT NULL DEFAULT 0 CHECK (scanned >= 0),
    changed         integer     NOT NULL DEFAULT 0 CHECK (changed >= 0),
    changed_other   integer     NOT NULL DEFAULT 0 CHECK (changed_other >= 0),
    requested_by    uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at      timestamptz NOT NULL,
    updated_at      timestamptz NOT NULL,
    finished_at     timestamptz NULL,
    UNIQUE (tenant_id, id),
    CONSTRAINT privacy_reviews_finished CHECK ((status = 'running') = (finished_at IS NULL))
);
-- One review at a time per company.
CREATE UNIQUE INDEX privacy_reviews_running ON privacy_reviews (tenant_id) WHERE status = 'running';
CREATE INDEX privacy_reviews_latest ON privacy_reviews (tenant_id, created_at DESC);

ALTER TABLE privacy_reviews ENABLE ROW LEVEL SECURITY;
ALTER TABLE privacy_reviews FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON privacy_reviews
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE privacy_reviews;
