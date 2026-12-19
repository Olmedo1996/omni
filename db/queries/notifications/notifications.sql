-- Spec 0030: notifications. Every query runs in tx.WithTenant (RLS) unless it says global.

-- name: ClaimNotificationEvent :execrows
-- 0 rows: the event was already counted for the person (§6).
INSERT INTO notification_events (tenant_id, user_id, event_id) VALUES (@tenant_id, @user_id, @event_id)
ON CONFLICT DO NOTHING;

-- name: UpsertNotification :one
-- One notice per person and conversation (§5.2), after ClaimNotificationEvent. A message the
-- person already read (a late fan-out) changes nothing and returns no row (§6). "assigned"
-- and "mention" are not replaced by "new message" while unread (§5.3). Events may arrive out
-- of order: the actor and the event are those of the latest activity.
INSERT INTO notifications (
    id, tenant_id, user_id, conversation_id, inbox_id, reason, count, actor_type, actor_id,
    last_event_id, last_seq, read_at, unread_since, last_activity_at
) VALUES (
    @id, @tenant_id, @user_id, @conversation_id, @inbox_id, @reason, 1, @actor_type, @actor_id,
    @last_event_id, @last_seq, sqlc.narg('read_at')::timestamptz, @at, @at
)
ON CONFLICT (tenant_id, user_id, conversation_id) DO UPDATE SET
    reason = CASE
        WHEN notifications.read_at IS NULL AND EXCLUDED.reason = 'new_message'
             AND notifications.reason IN ('assigned', 'mention') THEN notifications.reason
        ELSE EXCLUDED.reason END,
    count = CASE WHEN notifications.read_at IS NULL THEN notifications.count + 1 ELSE 1 END,
    actor_type = CASE WHEN EXCLUDED.last_activity_at >= notifications.last_activity_at THEN EXCLUDED.actor_type ELSE notifications.actor_type END,
    actor_id = CASE WHEN EXCLUDED.last_activity_at >= notifications.last_activity_at THEN EXCLUDED.actor_id ELSE notifications.actor_id END,
    last_event_id = CASE WHEN EXCLUDED.last_activity_at >= notifications.last_activity_at THEN EXCLUDED.last_event_id ELSE notifications.last_event_id END,
    last_seq = GREATEST(notifications.last_seq, EXCLUDED.last_seq),
    unread_since = CASE WHEN notifications.read_at IS NULL THEN notifications.unread_since ELSE EXCLUDED.unread_since END,
    -- An event the person wants only by email or push (§5.6) leaves the notice as it was.
    read_at = CASE WHEN EXCLUDED.read_at IS NULL THEN NULL ELSE notifications.read_at END,
    last_activity_at = GREATEST(notifications.last_activity_at, EXCLUDED.last_activity_at),
    updated_at = now()
WHERE EXCLUDED.last_seq = 0 OR EXCLUDED.last_seq > notifications.read_seq
RETURNING *;

-- name: GetNotification :one
SELECT * FROM notifications WHERE id = @id;

-- name: ListNotifications :many
-- The list of a person, newest activity first, only of the inboxes they see (§7).
SELECT * FROM notifications
 WHERE user_id = @user_id
   AND (@all_inboxes::boolean OR inbox_id = ANY(@inboxes::uuid[]))
   AND (NOT @unread_only::boolean OR read_at IS NULL)
   AND (NOT @has_cursor::boolean OR (last_activity_at, id) < (@cursor_at::timestamptz, @cursor_id::uuid))
 ORDER BY last_activity_at DESC, id DESC
 LIMIT @row_limit;

-- name: CountUnreadNotifications :one
SELECT count(*) FROM (
    SELECT 1 FROM notifications
     WHERE user_id = @user_id AND read_at IS NULL
       AND (@all_inboxes::boolean OR inbox_id = ANY(@inboxes::uuid[]))
     LIMIT @row_limit
) s;

-- name: MarkNotificationRead :one
UPDATE notifications SET read_at = COALESCE(read_at, @now), read_seq = GREATEST(read_seq, last_seq), updated_at = now()
 WHERE id = @id AND user_id = @user_id
RETURNING id;

-- name: MarkNotificationUnread :one
UPDATE notifications
   SET unread_since = CASE WHEN read_at IS NULL THEN unread_since ELSE @now END,
       read_at = NULL, updated_at = now()
 WHERE id = @id AND user_id = @user_id
RETURNING id;

-- name: MarkAllNotificationsRead :execrows
UPDATE notifications SET read_at = @now, read_seq = GREATEST(read_seq, last_seq), updated_at = now()
 WHERE user_id = @user_id AND read_at IS NULL;

-- name: MarkConversationNotificationRead :one
-- The person read the conversation up to seq: a message after it keeps the notice unread, and
-- a message up to it that arrives later no longer opens it (§6). Returns the notices that
-- became read.
WITH changed AS (
    UPDATE notifications
       SET read_seq = GREATEST(read_seq, @seq),
           read_at = CASE WHEN read_at IS NULL AND last_seq <= @seq THEN @now ELSE read_at END,
           updated_at = now()
     WHERE user_id = @user_id AND conversation_id = @conversation_id AND read_seq < @seq
    RETURNING (read_at IS NOT NULL AND read_at = @now) AS became_read
)
SELECT count(*) FILTER (WHERE became_read) FROM changed;

-- name: MarkNotificationEmailed :one
-- One email per unread period (§5.8): the second job to get here gets no row. A notice
-- stored read because the person wants it only by email (§5.6) has read_at <= unread_since;
-- one the person read since has read_at after it.
UPDATE notifications SET emailed_at = @now
 WHERE id = @id AND (read_at IS NULL OR read_at <= unread_since)
   AND (emailed_at IS NULL OR emailed_at < unread_since)
RETURNING *;

-- name: DeleteOldNotifications :execrows
DELETE FROM notifications WHERE last_activity_at < @before;

-- name: DeleteOldNotificationEvents :execrows
DELETE FROM notification_events WHERE created_at < @before;

-- name: TrimNotifications :execrows
-- Keeps the newest KeptPerPerson notices of each person (§5.11).
DELETE FROM notifications WHERE id IN (
    SELECT ranked.id FROM (
        SELECT n.id, row_number() OVER (PARTITION BY n.user_id ORDER BY n.last_activity_at DESC, n.id DESC) AS rn
          FROM notifications n
    ) ranked WHERE ranked.rn > sqlc.arg('keep')::bigint
);

-- name: ListTenantIDsForNotificationSweep :many
-- Global: the companies, for the daily retention, which then works inside each one.
SELECT id FROM tenants ORDER BY id;

-- name: ListNotificationPreferences :many
SELECT * FROM notification_preferences WHERE user_id = @user_id;

-- name: DeleteNotificationPreferences :exec
DELETE FROM notification_preferences WHERE user_id = @user_id;

-- name: InsertNotificationPreference :exec
INSERT INTO notification_preferences (tenant_id, user_id, reason, in_app, email, push)
VALUES (@tenant_id, @user_id, @reason, @in_app, @email, @push);

-- name: GetNotificationSettings :one
SELECT * FROM notification_settings WHERE user_id = @user_id;

-- name: UpsertNotificationSettings :exec
INSERT INTO notification_settings (tenant_id, user_id, sound_mode, sound_always)
VALUES (@tenant_id, @user_id, @sound_mode, @sound_always)
ON CONFLICT (tenant_id, user_id) DO UPDATE
   SET sound_mode = EXCLUDED.sound_mode, sound_always = EXCLUDED.sound_always, updated_at = now();

-- name: UpsertPushSubscription :exec
-- The same browser subscribing again takes the new keys and person (§6).
INSERT INTO push_subscriptions (id, tenant_id, user_id, endpoint_hash, secret, key_id, user_agent)
VALUES (@id, @tenant_id, @user_id, @endpoint_hash, @secret, @key_id, @user_agent)
ON CONFLICT (tenant_id, endpoint_hash) DO UPDATE
   SET user_id = EXCLUDED.user_id, secret = EXCLUDED.secret, key_id = EXCLUDED.key_id,
       user_agent = EXCLUDED.user_agent;

-- name: TrimPushSubscriptions :execrows
-- At most @keep browsers per person: the oldest go (§5.9).
DELETE FROM push_subscriptions WHERE id IN (
    SELECT s.id FROM push_subscriptions s WHERE s.user_id = sqlc.arg('owner')::uuid
     ORDER BY s.created_at DESC, s.id DESC OFFSET sqlc.arg('keep')::bigint
);

-- name: DeletePushSubscriptionByHash :exec
DELETE FROM push_subscriptions WHERE user_id = @user_id AND endpoint_hash = @endpoint_hash;

-- name: ListPushSubscriptions :many
SELECT * FROM push_subscriptions WHERE user_id = @user_id ORDER BY created_at, id;

-- name: DeletePushSubscription :exec
DELETE FROM push_subscriptions WHERE id = @id;

-- name: TouchPushSubscription :exec
UPDATE push_subscriptions SET last_used_at = @now WHERE id = @id;
