-- name: GetCallSettings :one
SELECT * FROM inbox_call_settings WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id;

-- name: SaveCallSettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO inbox_call_settings (tenant_id, inbox_id, enabled, missed_message, use_inbox_hours, callback_permission,
    permission_text, record, transcribe, version, updated_by, updated_at)
VALUES (@tenant_id, @inbox_id, @enabled, sqlc.narg(missed_message), @use_inbox_hours, @callback_permission,
    sqlc.narg(permission_text), @record, @transcribe, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id, inbox_id) DO UPDATE
SET enabled = EXCLUDED.enabled, missed_message = EXCLUDED.missed_message, use_inbox_hours = EXCLUDED.use_inbox_hours,
    callback_permission = EXCLUDED.callback_permission, permission_text = EXCLUDED.permission_text,
    record = EXCLUDED.record, transcribe = EXCLUDED.transcribe, version = inbox_call_settings.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at
WHERE inbox_call_settings.version = @version
RETURNING *;

-- name: AcceptingCalls :many
-- Which of the people take calls.
SELECT user_id FROM agent_call_settings
WHERE tenant_id = @tenant_id AND accepts_calls AND user_id = ANY(@users::uuid[]);

-- name: GetAgentCallSetting :one
SELECT accepts_calls FROM agent_call_settings WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: SaveAgentCallSetting :exec
INSERT INTO agent_call_settings (tenant_id, user_id, accepts_calls, updated_at)
VALUES (@tenant_id, @user_id, @accepts_calls, @now::timestamptz)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET accepts_calls = EXCLUDED.accepts_calls, updated_at = EXCLUDED.updated_at;

-- name: InsertCall :one
-- No row: the provider's id of the call was already recorded in this inbox.
INSERT INTO calls (tenant_id, id, inbox_id, conversation_id, provider, provider_call_id, direction, status, end_reason,
    started_by, ringing_at, ended_at, duration_seconds, sdp_offer, error_code, created_at)
VALUES (@tenant_id, @id, @inbox_id, @conversation_id, @provider, @provider_call_id, @direction, @status, sqlc.narg(end_reason),
    sqlc.narg(started_by), @ringing_at::timestamptz, sqlc.narg(ended_at)::timestamptz, sqlc.narg(duration_seconds),
    sqlc.narg(sdp_offer), sqlc.narg(error_code), @now::timestamptz)
ON CONFLICT (tenant_id, inbox_id, provider_call_id) DO NOTHING
RETURNING *;

-- name: GetCall :one
SELECT * FROM calls WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockCall :one
SELECT * FROM calls WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: LockCallByProvider :one
SELECT * FROM calls WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND provider_call_id = @provider_call_id FOR UPDATE;

-- name: BusyAgents :many
-- Which of the people are in an answered call now, or calling a customer.
SELECT DISTINCT (CASE WHEN status = 'in_progress' THEN accepted_by ELSE started_by END)::uuid AS user_id FROM calls
WHERE tenant_id = @tenant_id
  AND ((status = 'in_progress' AND accepted_by = ANY(@users::uuid[]))
    OR (status = 'ringing' AND direction = 'outbound' AND started_by = ANY(@users::uuid[])));

-- name: InsertRing :exec
INSERT INTO call_rings (tenant_id, call_id, user_id, rang_at) VALUES (@tenant_id, @call_id, @user_id, @now::timestamptz)
ON CONFLICT DO NOTHING;

-- name: ListRings :many
SELECT * FROM call_rings WHERE tenant_id = @tenant_id AND call_id = @call_id ORDER BY rang_at, user_id;

-- name: RejectRing :execrows
UPDATE call_rings SET rejected_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND call_id = @call_id AND user_id = @user_id AND rejected_at IS NULL;

-- name: AnswerCall :one
-- No row: it no longer rings (another agent answered, or it ended). The partial unique index
-- calls_one_per_agent refuses a second answered call of the same person.
UPDATE calls SET status = 'in_progress', accepted_by = @user_id, answered_at = @now::timestamptz, sdp_offer = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status = 'ringing' AND direction = 'inbound'
RETURNING *;

-- name: SetCallAnswer :one
-- The customer's phone answered the offer of a call the agent started. No row: it no longer rings.
UPDATE calls SET sdp_answer = @sdp_answer
WHERE tenant_id = @tenant_id AND id = @id AND status = 'ringing' AND direction = 'outbound'
RETURNING *;

-- name: AcceptOutboundCall :one
-- The customer picked up a call the agent started. No row: it no longer rings. The partial
-- unique index calls_one_per_agent refuses it when the agent is in another answered call.
UPDATE calls SET status = 'in_progress', accepted_by = started_by, answered_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'ringing' AND direction = 'outbound'
RETURNING *;

-- name: EndCall :one
-- No row: it had already ended.
UPDATE calls SET status = @status, end_reason = sqlc.narg(end_reason), ended_at = @ended_at::timestamptz,
    duration_seconds = sqlc.narg(duration_seconds), error_code = sqlc.narg(error_code), sdp_offer = NULL, sdp_answer = NULL
WHERE tenant_id = @tenant_id AND id = @id AND status IN ('ringing', 'in_progress')
RETURNING *;

-- name: LiveCalls :many
-- The calls that ring for the person (not rejected), the one they are calling and the one
-- they answered.
SELECT c.* FROM calls c
WHERE c.tenant_id = @tenant_id
  AND ((c.status = 'ringing' AND c.direction = 'inbound'
        AND EXISTS (SELECT 1 FROM call_rings r WHERE r.tenant_id = c.tenant_id AND r.call_id = c.id
                    AND r.user_id = @user_id AND r.rejected_at IS NULL))
    OR (c.status = 'ringing' AND c.direction = 'outbound' AND c.started_by = @user_id)
    OR (c.status = 'in_progress' AND c.accepted_by = @user_id))
ORDER BY c.ringing_at DESC
LIMIT 20;

-- name: ListCalls :many
-- A page of calls, newest first; nil inboxes means every inbox (an administrator).
SELECT * FROM calls
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(inboxes)::uuid[] IS NULL OR inbox_id = ANY(sqlc.narg(inboxes)::uuid[]))
  AND (sqlc.narg(inbox_id)::uuid IS NULL OR inbox_id = sqlc.narg(inbox_id)::uuid)
  AND (sqlc.narg(direction)::text IS NULL OR direction = sqlc.narg(direction)::text)
  AND (sqlc.narg(statuses)::text[] IS NULL OR status = ANY(sqlc.narg(statuses)::text[]))
  AND (sqlc.narg(agent_id)::uuid IS NULL OR accepted_by = sqlc.narg(agent_id)::uuid)
  AND (sqlc.narg(conversation_id)::uuid IS NULL OR conversation_id = sqlc.narg(conversation_id)::uuid)
  AND (sqlc.narg(after_at)::timestamptz IS NULL OR (created_at, id) < (sqlc.narg(after_at)::timestamptz, sqlc.narg(after_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @max_rows;

-- name: StaleRinging :many
-- Calls that rang longer than the provider would let them, one sweep at a time.
SELECT * FROM calls
WHERE tenant_id = @tenant_id AND status = 'ringing' AND ringing_at < @before::timestamptz
ORDER BY ringing_at
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- name: InProgressCalls :many
SELECT * FROM calls
WHERE tenant_id = @tenant_id AND status = 'in_progress'
ORDER BY ringing_at
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- name: ListTenantIDs :many
-- Every company (global transaction, for the sweep; tenants has no row level security).
SELECT id FROM tenants ORDER BY id;

-- name: GetCallPermission :one
SELECT * FROM contact_call_permissions WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND contact_id = @contact_id;

-- name: LockCallPermission :one
SELECT * FROM contact_call_permissions WHERE tenant_id = @tenant_id AND inbox_id = @inbox_id AND contact_id = @contact_id
FOR UPDATE;

-- name: SaveCallPermission :one
INSERT INTO contact_call_permissions (tenant_id, inbox_id, contact_id, status, expires_at, requested_at, requested_by, updated_at)
VALUES (@tenant_id, @inbox_id, @contact_id, @status, sqlc.narg(expires_at)::timestamptz, sqlc.narg(requested_at)::timestamptz,
    sqlc.narg(requested_by), @now::timestamptz)
ON CONFLICT (tenant_id, inbox_id, contact_id) DO UPDATE
SET status = EXCLUDED.status, expires_at = EXCLUDED.expires_at, requested_at = EXCLUDED.requested_at,
    requested_by = EXCLUDED.requested_by, updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: SetCallRecord :one
-- The inbox records its calls: the call answered now is recorded (spec 0069 part 3).
UPDATE calls SET record = true
WHERE tenant_id = @tenant_id AND id = @id AND status = 'in_progress'
RETURNING *;

-- name: InsertRecordingPart :execrows
-- A part sent twice is kept once.
INSERT INTO call_recording_parts (tenant_id, call_id, n, data) VALUES (@tenant_id, @call_id, @n, @data)
ON CONFLICT (tenant_id, call_id, n) DO NOTHING;

-- name: AddRecordingPart :one
-- The recording grows by a part: it is recording, in the format of its first part.
UPDATE calls SET recording_state = 'recording', recording_type = COALESCE(recording_type, @recording_type),
    recording_bytes = recording_bytes + @bytes
WHERE tenant_id = @tenant_id AND id = @id AND (recording_state IS NULL OR recording_state = 'recording')
RETURNING *;

-- name: CountRecordingParts :one
SELECT count(*)::int AS parts FROM call_recording_parts WHERE tenant_id = @tenant_id AND call_id = @call_id;

-- name: RecordingParts :many
SELECT n, data FROM call_recording_parts WHERE tenant_id = @tenant_id AND call_id = @call_id ORDER BY n;

-- name: SetRecordingState :one
UPDATE calls SET recording_state = @recording_state WHERE tenant_id = @tenant_id AND id = @id RETURNING *;

-- name: DeleteRecordingParts :exec
DELETE FROM call_recording_parts WHERE tenant_id = @tenant_id AND call_id = @call_id;

-- name: OpenRecordings :many
-- Recordings of calls that ended while nobody finished them: the tab closed, or the browser
-- never said it was done.
SELECT * FROM calls
WHERE tenant_id = @tenant_id AND recording_state = 'recording' AND status <> 'in_progress'
  AND ended_at < @before::timestamptz
ORDER BY ended_at
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;
