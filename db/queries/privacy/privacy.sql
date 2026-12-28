-- name: GetPrivacySettings :one
SELECT * FROM privacy_settings WHERE tenant_id = @tenant_id;

-- name: UpsertPrivacySettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO privacy_settings (tenant_id, rules, custom, version, updated_by, updated_at)
VALUES (@tenant_id, @rules::text[], @custom::jsonb, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET rules = EXCLUDED.rules, custom = EXCLUDED.custom, version = privacy_settings.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at
WHERE privacy_settings.version = @version
RETURNING *;
