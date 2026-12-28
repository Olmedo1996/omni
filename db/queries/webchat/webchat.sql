-- Spec 0028: the web widget. Every query runs inside tx.WithTenant: RLS limits the rows to
-- the company and the explicit tenant_id keeps the indexes in use.

-- name: GetWidget :one
SELECT * FROM webchat_widgets WHERE tenant_id = @tenant_id AND connection_id = @connection_id;

-- name: SaveWidget :one
-- Version 0 creates the row (the widget kept the defaults until now); any other version must
-- match the stored one, or nothing comes back (a conflict).
INSERT INTO webchat_widgets (
    tenant_id, connection_id, color, welcome_title, welcome_tagline, reply_time, position, locale,
    prechat_enabled, prechat_message, prechat_name, prechat_email, prechat_phone,
    email_collect, end_conversation, allowed_domains, hmac_required, allow_attachments, created_at, updated_at
) VALUES (
    @tenant_id, @connection_id, @color, @welcome_title, @welcome_tagline, @reply_time, @position, @locale,
    @prechat_enabled, @prechat_message, @prechat_name, @prechat_email, @prechat_phone,
    @email_collect, @end_conversation, @allowed_domains::text[], @hmac_required, @allow_attachments, @now::timestamptz, @now::timestamptz
)
ON CONFLICT (tenant_id, connection_id) DO UPDATE SET
    color = EXCLUDED.color, welcome_title = EXCLUDED.welcome_title, welcome_tagline = EXCLUDED.welcome_tagline,
    reply_time = EXCLUDED.reply_time, position = EXCLUDED.position, locale = EXCLUDED.locale,
    prechat_enabled = EXCLUDED.prechat_enabled, prechat_message = EXCLUDED.prechat_message,
    prechat_name = EXCLUDED.prechat_name, prechat_email = EXCLUDED.prechat_email, prechat_phone = EXCLUDED.prechat_phone,
    email_collect = EXCLUDED.email_collect, end_conversation = EXCLUDED.end_conversation,
    allowed_domains = EXCLUDED.allowed_domains, hmac_required = EXCLUDED.hmac_required,
    allow_attachments = EXCLUDED.allow_attachments,
    version = webchat_widgets.version + 1, updated_at = EXCLUDED.updated_at
WHERE webchat_widgets.version = @version
RETURNING *;

-- name: InsertVisitor :one
INSERT INTO widget_visitors (id, tenant_id, connection_id, token_hash, origin, page_url, locale, browser, expires_at, created_at, last_active_at)
VALUES (@id, @tenant_id, @connection_id, @token_hash, @origin, sqlc.narg('page_url'), sqlc.narg('locale'), sqlc.narg('browser'),
        @expires_at, @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: VisitorByToken :one
-- A live visitor of the token (not revoked, not expired), locked when the caller changes it.
SELECT * FROM widget_visitors
WHERE tenant_id = @tenant_id AND token_hash = @token_hash AND revoked_at IS NULL AND expires_at > @now
FOR UPDATE;

-- name: TouchVisitor :one
-- A new session or a message: the token lives VisitorTTL more from now.
UPDATE widget_visitors SET
    expires_at = @expires_at, last_active_at = @now::timestamptz,
    page_url = COALESCE(sqlc.narg('page_url'), page_url), locale = COALESCE(sqlc.narg('locale'), locale),
    browser = COALESCE(sqlc.narg('browser'), browser)
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: SetVisitorContact :one
UPDATE widget_visitors SET contact_id = @contact_id, verified_identifier = sqlc.narg('verified_identifier')
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: RevokeVisitor :exec
UPDATE widget_visitors SET revoked_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND revoked_at IS NULL;

-- name: MarkVisitorsOnline :exec
-- The visitor socket is open: the widget counts as open until @until.
UPDATE widget_visitors SET online_until = @until::timestamptz
WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: ContactOnline :one
-- Whether any visitor of the contact on the connection has the widget open.
SELECT EXISTS (
    SELECT 1 FROM widget_visitors
    WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND contact_id = @contact_id
      AND revoked_at IS NULL AND online_until > @now
)::boolean;

-- name: LatestVisitorPage :one
-- Where the contact last wrote from on the connection, for the email notice.
SELECT page_url, origin FROM widget_visitors
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND contact_id = @contact_id
ORDER BY last_active_at DESC
LIMIT 1;

-- name: VisitorOfContact :one
-- The latest visitor of the contact on the connection, for the conversation panel, and
-- whether any of its live visitors has the widget open.
SELECT v.page_url, v.browser, EXISTS (
    SELECT 1 FROM widget_visitors o
    WHERE o.tenant_id = v.tenant_id AND o.connection_id = v.connection_id AND o.contact_id = v.contact_id
      AND o.revoked_at IS NULL AND o.online_until > @now::timestamptz
)::boolean AS online
FROM widget_visitors v
WHERE v.tenant_id = @tenant_id AND v.connection_id = @connection_id AND v.contact_id = @contact_id
ORDER BY v.last_active_at DESC
LIMIT 1;

-- name: DeleteStaleVisitors :execrows
-- Visitors whose token expired or was revoked before @before (spec 0028 §8: 30 days).
DELETE FROM widget_visitors
WHERE tenant_id = @tenant_id AND (expires_at < @before OR revoked_at < @before);

-- name: ListTenantIDs :many
-- The companies, for the daily cleanup, which then works inside each one.
SELECT id FROM tenants ORDER BY id;

-- name: GetConversationState :one
SELECT * FROM webchat_conversations WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id;

-- name: ClaimEmailAsk :one
-- The card that asks for an email is shown once per conversation: only the first caller
-- gets a row back.
INSERT INTO webchat_conversations (tenant_id, conversation_id, email_asked_at)
VALUES (@tenant_id, @conversation_id, @now::timestamptz)
ON CONFLICT (tenant_id, conversation_id) DO UPDATE SET email_asked_at = EXCLUDED.email_asked_at
WHERE webchat_conversations.email_asked_at IS NULL
RETURNING conversation_id;

-- name: ClaimNotice :one
-- One email notice per conversation every 30 minutes at most: only the caller that moves
-- notice_sent_at gets a row back.
INSERT INTO webchat_conversations (tenant_id, conversation_id, notice_sent_at)
VALUES (@tenant_id, @conversation_id, @now::timestamptz)
ON CONFLICT (tenant_id, conversation_id) DO UPDATE SET notice_sent_at = EXCLUDED.notice_sent_at
WHERE webchat_conversations.notice_sent_at IS NULL OR webchat_conversations.notice_sent_at <= @not_after::timestamptz
RETURNING conversation_id;

-- name: AdvanceSeen :one
-- How far the visitor read only moves forward.
INSERT INTO webchat_conversations (tenant_id, conversation_id, seen_seq)
VALUES (@tenant_id, @conversation_id, @seq)
ON CONFLICT (tenant_id, conversation_id) DO UPDATE SET seen_seq = GREATEST(webchat_conversations.seen_seq, EXCLUDED.seen_seq)
RETURNING seen_seq;

-- Spec 0037: merging two contacts moves the visitor sessions of the merged one.

-- name: MoveVisitorsOfContact :many
UPDATE widget_visitors SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id
RETURNING id;

-- name: MoveVisitorsByIDs :exec
UPDATE widget_visitors SET contact_id = @to_id
WHERE tenant_id = @tenant_id AND contact_id = @from_id AND id = ANY(@ids::uuid[]);

-- name: VerifiedIdentifierOfContact :one
-- Spec 0064: the identifier the company's site signed for the contact's newest verified
-- visitor on the connection; the AI's external actions trust only this one.
SELECT verified_identifier::text FROM widget_visitors
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND contact_id = @contact_id
  AND verified_identifier IS NOT NULL AND revoked_at IS NULL
ORDER BY last_active_at DESC
LIMIT 1;
