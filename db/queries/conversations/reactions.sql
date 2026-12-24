-- Reactions to messages (spec 0045). Every query filters by tenant_id even though RLS does.

-- name: ReactionsForMessages :many
SELECT * FROM message_reactions
WHERE tenant_id = @tenant_id AND message_id = ANY(@message_ids::uuid[]) AND emoji <> ''
ORDER BY reacted_at, id;

-- name: SetContactReaction :execrows
-- A late event (older than what is stored) changes nothing.
INSERT INTO message_reactions (id, tenant_id, message_id, conversation_id, actor, emoji, reacted_at, updated_at)
VALUES (@id, @tenant_id, @message_id, @conversation_id, 'contact', @emoji, @reacted_at, @now)
ON CONFLICT (tenant_id, message_id, actor, coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid))
DO UPDATE SET emoji = EXCLUDED.emoji, reacted_at = EXCLUDED.reacted_at, updated_at = EXCLUDED.updated_at
WHERE message_reactions.reacted_at <= EXCLUDED.reacted_at AND message_reactions.emoji IS DISTINCT FROM EXCLUDED.emoji;

-- name: SetUserReaction :execrows
INSERT INTO message_reactions (id, tenant_id, message_id, conversation_id, actor, user_id, owner_id, emoji, reacted_at, updated_at)
VALUES (@id, @tenant_id, @message_id, @conversation_id, 'user', @user_id, @user_id, @emoji, @now, @now)
ON CONFLICT (tenant_id, message_id, actor, coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid))
DO UPDATE SET emoji = EXCLUDED.emoji, reacted_at = EXCLUDED.reacted_at, updated_at = EXCLUDED.updated_at
WHERE message_reactions.emoji <> EXCLUDED.emoji;

-- name: DeleteUserReaction :execrows
DELETE FROM message_reactions
WHERE tenant_id = @tenant_id AND message_id = @message_id AND actor = 'user' AND owner_id = @user_id;

-- name: SetBusinessReaction :one
-- The company's reaction, put or removed (emoji ''). @deliver marks it to send.
INSERT INTO message_reactions (id, tenant_id, message_id, conversation_id, actor, user_id, emoji, reacted_at, delivery, updated_at)
VALUES (@id, @tenant_id, @message_id, @conversation_id, 'business', @user_id, @emoji, @now,
        CASE WHEN @deliver::boolean THEN 'pending' END, @now)
ON CONFLICT (tenant_id, message_id, actor, coalesce(owner_id, '00000000-0000-0000-0000-000000000000'::uuid))
DO UPDATE SET emoji = EXCLUDED.emoji, user_id = EXCLUDED.user_id, reacted_at = EXCLUDED.reacted_at,
              delivery = EXCLUDED.delivery, failure_code = NULL, updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: LockBusinessReaction :one
SELECT * FROM message_reactions
WHERE tenant_id = @tenant_id AND message_id = @message_id AND actor = 'business'
FOR UPDATE;

-- name: MarkReactionSent :one
-- Records what reached the provider. The row stays pending if the reaction changed while
-- it was being sent.
UPDATE message_reactions
SET sent_emoji = @sent::text, provider_id = sqlc.narg(provider_id)::text,
    delivery = CASE WHEN emoji = @sent::text THEN 'sent' ELSE 'pending' END, failure_code = NULL, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkReactionFailed :exec
UPDATE message_reactions
SET delivery = 'failed', failure_code = @code, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND delivery IS NOT NULL;

-- name: ReactionByProviderID :one
SELECT r.* FROM message_reactions r
JOIN messages m ON m.tenant_id = r.tenant_id AND m.id = r.message_id
WHERE r.tenant_id = @tenant_id AND r.provider_id = @provider_id AND m.connection_id = @connection_id;
