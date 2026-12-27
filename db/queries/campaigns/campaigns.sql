-- Spec 0059: campaigns, their recipients and the company's marketing keywords. Every query
-- filters by tenant_id even though RLS filters too.

-- name: InsertCampaign :one
INSERT INTO campaigns (id, tenant_id, name, inbox_id, channel, template_name, template_lang, email_subject, email_body,
    variables, audience_filter, audience_view_id, consent_mode, rate_per_minute, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @inbox_id, @channel, @template_name, @template_lang, @email_subject, @email_body,
    @variables, @audience_filter, @audience_view_id, @consent_mode, @rate_per_minute, @created_by, @now::timestamptz, @now::timestamptz)
RETURNING *;

-- name: GetCampaign :one
SELECT * FROM campaigns WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockCampaign :one
SELECT * FROM campaigns WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListCampaigns :many
-- Newest first, keyset after (created_at, id).
SELECT * FROM campaigns
WHERE tenant_id = @tenant_id
  AND (NOT @has_after::bool OR (created_at, id) < (@after_at::timestamptz, @after_id::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: UpdateDraft :one
-- No row: not a draft any more, or another version.
UPDATE campaigns
SET name = @name, inbox_id = @inbox_id, channel = @channel, template_name = @template_name, template_lang = @template_lang,
    email_subject = @email_subject, email_body = @email_body, variables = @variables, audience_filter = @audience_filter, audience_view_id = @audience_view_id,
    consent_mode = @consent_mode, rate_per_minute = @rate_per_minute,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'draft' AND version = @expected_version
RETURNING *;

-- name: DeleteDraft :execrows
DELETE FROM campaigns WHERE tenant_id = @tenant_id AND id = @id AND status = 'draft' AND version = @expected_version;

-- name: SetCampaignStatus :one
-- The state changes of a person, with the version read; the caller checked the transition.
UPDATE campaigns
SET status = @status, scheduled_at = sqlc.narg(scheduled_at)::timestamptz, pause_reason = sqlc.narg(pause_reason)::text,
    next_batch_at = sqlc.narg(next_batch_at)::timestamptz, finished_at = sqlc.narg(finished_at)::timestamptz,
    failures_in_row = CASE WHEN @status = 'running' THEN 0 ELSE failures_in_row END,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND version = @expected_version
RETURNING *;

-- name: StartCampaign :one
-- The scheduler's start: once, from scheduled, when its time came.
UPDATE campaigns
SET status = 'running', started_at = @now::timestamptz, next_batch_at = @now::timestamptz,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'scheduled' AND scheduled_at <= @now::timestamptz
RETURNING *;

-- name: SetNextBatch :exec
UPDATE campaigns SET next_batch_at = @next_batch_at::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: CompleteCampaign :execrows
UPDATE campaigns
SET status = 'completed', finished_at = @now::timestamptz, next_batch_at = NULL,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running';

-- name: AutoPause :execrows
-- A pause the campaign takes by itself, with its reason.
UPDATE campaigns
SET status = 'paused', pause_reason = @pause_reason, next_batch_at = NULL,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'running';

-- name: AddFailure :one
UPDATE campaigns SET failures_in_row = failures_in_row + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING failures_in_row;

-- name: ResetFailures :exec
UPDATE campaigns SET failures_in_row = 0 WHERE tenant_id = @tenant_id AND id = @id AND failures_in_row <> 0;

-- name: InsertRecipient :execrows
-- The audience is frozen once: a contact already listed is not listed again.
INSERT INTO campaign_recipients (id, tenant_id, campaign_id, contact_id, status, reason, created_at, updated_at)
VALUES (@id, @tenant_id, @campaign_id, @contact_id, @status, sqlc.narg(reason)::text, @now::timestamptz, @now::timestamptz)
ON CONFLICT (campaign_id, contact_id) DO NOTHING;

-- name: TakePending :many
-- The next batch: pending recipients nobody else is taking, marked as sending.
UPDATE campaign_recipients r SET status = 'sending', updated_at = @now::timestamptz
WHERE r.id IN (
    SELECT p.id FROM campaign_recipients p
    WHERE p.tenant_id = @tenant_id AND p.campaign_id = @campaign_id AND p.status = 'pending'
    ORDER BY p.id
    LIMIT @lim
    FOR UPDATE SKIP LOCKED)
RETURNING r.id, r.contact_id;

-- name: LockRecipient :one
SELECT * FROM campaign_recipients WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: FinishRecipient :exec
UPDATE campaign_recipients
SET status = @status, reason = sqlc.narg(reason)::text, conversation_id = sqlc.narg(conversation_id)::uuid,
    message_id = sqlc.narg(message_id)::uuid, sent_at = sqlc.narg(sent_at)::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id;

-- name: SkipPending :execrows
-- A cancelled campaign leaves its pending recipients out.
UPDATE campaign_recipients SET status = 'skipped', reason = @reason, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND campaign_id = @campaign_id AND status = 'pending';

-- name: FailStaleSending :execrows
-- Recipients whose send job gave up long ago.
UPDATE campaign_recipients SET status = 'failed', reason = 'send_error', updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND campaign_id = @campaign_id AND status = 'sending' AND updated_at < @before::timestamptz;

-- name: CountOpen :one
SELECT count(*) FILTER (WHERE status = 'pending') AS pending, count(*) FILTER (WHERE status = 'sending') AS sending
FROM campaign_recipients WHERE tenant_id = @tenant_id AND campaign_id = @campaign_id;

-- name: CampaignReport :one
-- The numbers of a campaign. Delivered and read come from the message; a reply is a message
-- of the customer in that conversation within 7 days after the send (domain.ReplyWindow).
SELECT
  count(*)                                              AS total,
  count(*) FILTER (WHERE r.status = 'pending')          AS pending,
  count(*) FILTER (WHERE r.status = 'sending')          AS sending,
  count(*) FILTER (WHERE r.status = 'sent')             AS sent,
  count(*) FILTER (WHERE r.status = 'failed' OR m.delivery_status = 'failed') AS failed,
  count(*) FILTER (WHERE r.status = 'skipped')          AS skipped,
  count(*) FILTER (WHERE m.delivery_status IN ('delivered', 'read')) AS delivered,
  count(*) FILTER (WHERE m.delivery_status = 'read')    AS read,
  count(*) FILTER (WHERE r.status = 'sent' AND EXISTS (
      SELECT 1 FROM messages x
      WHERE x.tenant_id = r.tenant_id AND x.conversation_id = r.conversation_id AND x.direction = 'incoming'
        AND x.kind = 'message' AND x.created_at > r.sent_at AND x.created_at <= r.sent_at + interval '7 days')) AS replied
FROM campaign_recipients r
LEFT JOIN messages m ON m.tenant_id = r.tenant_id AND m.id = r.message_id
WHERE r.tenant_id = @tenant_id AND r.campaign_id = @campaign_id;

-- name: SkipReasons :many
SELECT coalesce(reason, '')::text AS reason, count(*) AS n FROM campaign_recipients
WHERE tenant_id = @tenant_id AND campaign_id = @campaign_id AND status IN ('skipped', 'failed')
GROUP BY reason ORDER BY n DESC;

-- name: ListRecipients :many
-- A page of a campaign's recipients, in id order, with the contact's name and the state of
-- the message. state: empty for every one, or pending, sent, failed, skipped, delivered, read, replied.
SELECT r.id, r.contact_id, r.status, r.reason, r.conversation_id, r.sent_at,
  ct.name AS contact_name, coalesce(m.delivery_status, '')::text AS delivery,
  (r.status = 'sent' AND EXISTS (
      SELECT 1 FROM messages x
      WHERE x.tenant_id = r.tenant_id AND x.conversation_id = r.conversation_id AND x.direction = 'incoming'
        AND x.kind = 'message' AND x.created_at > r.sent_at AND x.created_at <= r.sent_at + interval '7 days'))::bool AS replied
FROM campaign_recipients r
JOIN contacts ct ON ct.tenant_id = r.tenant_id AND ct.id = r.contact_id
LEFT JOIN messages m ON m.tenant_id = r.tenant_id AND m.id = r.message_id
WHERE r.tenant_id = @tenant_id AND r.campaign_id = @campaign_id AND r.id > @after::uuid
  AND (@state::text = ''
    OR (@state = 'pending' AND r.status IN ('pending', 'sending'))
    OR (@state = 'sent' AND r.status = 'sent')
    OR (@state = 'failed' AND (r.status = 'failed' OR m.delivery_status = 'failed'))
    OR (@state = 'skipped' AND r.status = 'skipped')
    OR (@state = 'delivered' AND m.delivery_status IN ('delivered', 'read'))
    OR (@state = 'read' AND m.delivery_status = 'read')
    OR (@state = 'replied' AND r.status = 'sent' AND EXISTS (
      SELECT 1 FROM messages x
      WHERE x.tenant_id = r.tenant_id AND x.conversation_id = r.conversation_id AND x.direction = 'incoming'
        AND x.kind = 'message' AND x.created_at > r.sent_at AND x.created_at <= r.sent_at + interval '7 days')))
ORDER BY r.id
LIMIT @lim;

-- name: GetKeywords :one
SELECT * FROM tenant_marketing_settings WHERE tenant_id = @tenant_id;

-- name: SaveKeywords :one
-- version 0 creates the row; another version than the stored one changes nothing.
INSERT INTO tenant_marketing_settings AS s (tenant_id, opt_out_words, opt_out_reply, opt_in_words, opt_in_reply, updated_at)
VALUES (@tenant_id, @opt_out_words, @opt_out_reply, @opt_in_words, @opt_in_reply, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET opt_out_words = EXCLUDED.opt_out_words, opt_out_reply = EXCLUDED.opt_out_reply,
    opt_in_words = EXCLUDED.opt_in_words, opt_in_reply = EXCLUDED.opt_in_reply,
    version = s.version + 1, updated_at = EXCLUDED.updated_at
WHERE s.version = @expected_version
RETURNING *;

-- name: InboxProvider :one
-- The provider of an inbox's connection: a campaign needs one that sends templates.
SELECT cc.provider, (i.archived_at IS NOT NULL)::bool AS archived FROM inboxes i
JOIN channel_connections cc ON cc.tenant_id = i.tenant_id AND cc.id = i.connection_id
WHERE i.tenant_id = @tenant_id AND i.id = @id;

-- name: DueCampaigns :many
-- Global: the campaigns whose start or next batch came, for the tick of every minute.
SELECT tenant_id, id FROM campaigns
WHERE (status = 'scheduled' AND scheduled_at <= @now::timestamptz)
   OR (status = 'running' AND (next_batch_at IS NULL OR next_batch_at <= @now::timestamptz))
ORDER BY coalesce(next_batch_at, scheduled_at)
LIMIT @lim;

-- name: UnsubscribeToken :one
-- The unsubscribe token of an email recipient: the one given now, or the one of an earlier try,
-- so a retried send writes the same link.
UPDATE campaign_recipients SET unsubscribe_token = coalesce(unsubscribe_token, @token), updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING unsubscribe_token::text;

-- name: RecipientByUnsubscribe :one
-- The recipient of an unsubscribe link, in the company of the token.
SELECT r.id, r.campaign_id, r.contact_id, c.name AS campaign_name
FROM campaign_recipients r
JOIN campaigns c ON c.tenant_id = r.tenant_id AND c.id = r.campaign_id
WHERE r.tenant_id = @tenant_id AND r.unsubscribe_token = @token;
