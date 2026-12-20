-- Spec 0037: merging two contacts of a company into one.
--
-- contacts.merged_into_id / merged_at: the contact that was merged away. It stays deleted,
--   without email or phone (so the kept contact can take them), and its link leads to the
--   contact that was kept.
-- contact_merges: one row per merge, with what is needed to undo it during 7 days. The undo
--   data (original values and the ids that moved) holds personal data, so the daily job of
--   the contacts module empties it after 7 days and erasing the kept contact empties it at once.
-- contact_events.kind gains 'merged' and 'unmerged'.

-- +goose Up

ALTER TABLE contacts ADD COLUMN merged_into_id uuid NULL;
ALTER TABLE contacts ADD COLUMN merged_at timestamptz NULL;
ALTER TABLE contacts ADD CONSTRAINT contacts_merged_into_fk
    FOREIGN KEY (tenant_id, merged_into_id) REFERENCES contacts (tenant_id, id);
-- A merged contact is deleted, has no email or phone and is not merged into itself.
ALTER TABLE contacts ADD CONSTRAINT contacts_merged_state CHECK (
    (merged_into_id IS NULL) = (merged_at IS NULL)
    AND (merged_into_id IS NULL OR (
        deleted_at IS NOT NULL AND email IS NULL AND phone IS NULL AND merged_into_id <> id
    ))
);
CREATE INDEX contacts_merged_into ON contacts (tenant_id, merged_into_id) WHERE merged_into_id IS NOT NULL;

ALTER TABLE contact_events DROP CONSTRAINT contact_events_kind_check;
ALTER TABLE contact_events ADD CONSTRAINT contact_events_kind_check CHECK (kind IN (
    'created', 'updated', 'blocked', 'unblocked', 'deleted', 'restored', 'restored_by_message', 'erased',
    'merged', 'unmerged'
));
-- Which other contact a merge entry is about (shown as "merged with …"); NULL for the rest.
ALTER TABLE contact_events ADD COLUMN other_contact_id uuid NULL;
ALTER TABLE contact_events ADD COLUMN merge_id uuid NULL;

CREATE TABLE contact_merges (
    id             uuid        PRIMARY KEY,              -- UUIDv7 generated in Go (ADR-0018)
    tenant_id      uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    kept_id        uuid        NOT NULL,
    merged_id      uuid        NOT NULL,
    actor_user_id  uuid        NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at     timestamptz NOT NULL DEFAULT now(),
    undone_at      timestamptz NULL,
    undone_by      uuid        NULL REFERENCES users (id) ON DELETE RESTRICT,
    -- Undo data: NULL once it expired, was used or the kept contact was erased.
    undo           jsonb       NULL,
    FOREIGN KEY (tenant_id, kept_id) REFERENCES contacts (tenant_id, id),
    FOREIGN KEY (tenant_id, merged_id) REFERENCES contacts (tenant_id, id),
    CONSTRAINT contact_merges_distinct CHECK (kept_id <> merged_id),
    CONSTRAINT contact_merges_undone CHECK ((undone_at IS NULL) = (undone_by IS NULL)),
    CONSTRAINT contact_merges_undone_empty CHECK (undone_at IS NULL OR undo IS NULL)
);
CREATE INDEX contact_merges_by_kept ON contact_merges (tenant_id, kept_id, created_at DESC);
CREATE INDEX contact_merges_by_merged ON contact_merges (tenant_id, merged_id, created_at DESC);
-- The daily job finds the undo data that expired.
CREATE INDEX contact_merges_undo_expiry ON contact_merges (created_at) WHERE undo IS NOT NULL;

ALTER TABLE contact_merges ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_merges FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_merges
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE contact_merges;
ALTER TABLE contact_events DROP COLUMN merge_id;
ALTER TABLE contact_events DROP COLUMN other_contact_id;
DELETE FROM contact_events WHERE kind IN ('merged', 'unmerged');
ALTER TABLE contact_events DROP CONSTRAINT contact_events_kind_check;
ALTER TABLE contact_events ADD CONSTRAINT contact_events_kind_check CHECK (kind IN (
    'created', 'updated', 'blocked', 'unblocked', 'deleted', 'restored', 'restored_by_message', 'erased'
));
DROP INDEX contacts_merged_into;
ALTER TABLE contacts DROP CONSTRAINT contacts_merged_state;
ALTER TABLE contacts DROP CONSTRAINT contacts_merged_into_fk;
ALTER TABLE contacts DROP COLUMN merged_at;
ALTER TABLE contacts DROP COLUMN merged_into_id;
