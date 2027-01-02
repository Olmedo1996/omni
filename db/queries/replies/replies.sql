-- Every query filters by tenant_id even though RLS filters too. A personal row is only
-- ever read for its owner: the use cases pass the person of the request as @user_id.

-- name: InsertReply :one
INSERT INTO canned_replies (id, tenant_id, owner_user_id, shortcut, title, body, options, created_by, updated_by, created_at, updated_at)
VALUES (@id, @tenant_id, sqlc.narg(owner_user_id)::uuid, @shortcut, @title, @body, sqlc.narg(options)::jsonb, @user_id, @user_id, @now, @now)
RETURNING *;

-- name: GetReply :one
-- A shared reply, or a personal one of @user_id.
SELECT * FROM canned_replies
WHERE tenant_id = @tenant_id AND id = @id AND (owner_user_id IS NULL OR owner_user_id = @user_id);

-- name: ListReplies :many
-- The shared replies and the personal ones of @user_id. With @q: a shortcut that starts
-- with it first, then one that contains it, then a match in the title or the text; a
-- personal one before a shared one with the same shortcut (spec 0024 §4).
SELECT * FROM canned_replies
WHERE tenant_id = @tenant_id
  AND (owner_user_id IS NULL OR owner_user_id = @user_id)
  AND (@scope::text = 'all' OR (@scope = 'shared' AND owner_user_id IS NULL) OR (@scope = 'mine' AND owner_user_id IS NOT NULL))
  AND (@q::text = '' OR shortcut ILIKE '%' || @q || '%' OR title ILIKE '%' || @q || '%' OR body ILIKE '%' || @q || '%')
ORDER BY
  CASE WHEN @q = '' THEN 0 WHEN shortcut ILIKE @q || '%' THEN 0 WHEN shortcut ILIKE '%' || @q || '%' THEN 1 ELSE 2 END,
  shortcut, (owner_user_id IS NULL), id
LIMIT @lim;

-- name: UpdateReply :one
-- Only at the version the person read; no row means not found or another version.
UPDATE canned_replies
SET shortcut = @shortcut, title = @title, body = @body, options = sqlc.narg(options)::jsonb, version = version + 1, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteReply :execrows
DELETE FROM canned_replies WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountSharedReplies :one
SELECT count(*) FROM canned_replies WHERE tenant_id = @tenant_id AND owner_user_id IS NULL;

-- name: CountPersonalReplies :one
SELECT count(*) FROM canned_replies WHERE tenant_id = @tenant_id AND owner_user_id = @user_id;

-- name: InsertMacro :one
INSERT INTO macros (id, tenant_id, owner_user_id, name, actions, created_by, updated_by, created_at, updated_at)
VALUES (@id, @tenant_id, sqlc.narg(owner_user_id)::uuid, @name, @actions, @user_id, @user_id, @now, @now)
RETURNING *;

-- name: GetMacro :one
SELECT * FROM macros
WHERE tenant_id = @tenant_id AND id = @id AND (owner_user_id IS NULL OR owner_user_id = @user_id);

-- name: ListMacros :many
-- The shared macros and the personal ones of @user_id, personal first, by name.
SELECT * FROM macros
WHERE tenant_id = @tenant_id AND (owner_user_id IS NULL OR owner_user_id = @user_id)
ORDER BY (owner_user_id IS NULL), lower(name), id;

-- name: UpdateMacro :one
UPDATE macros
SET name = @name, actions = @actions, version = version + 1, updated_by = @user_id, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteMacro :execrows
DELETE FROM macros WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountSharedMacros :one
SELECT count(*) FROM macros WHERE tenant_id = @tenant_id AND owner_user_id IS NULL;

-- name: CountPersonalMacros :one
SELECT count(*) FROM macros WHERE tenant_id = @tenant_id AND owner_user_id = @user_id;

-- name: InsertApplication :execrows
-- The key decides: of two requests with the same key, one inserts and the other waits for
-- it to commit and then inserts nothing.
INSERT INTO macro_applications (id, tenant_id, idempotency_key, macro_id, conversation_id, actor_user_id, result, created_at)
VALUES (@id, @tenant_id, @idempotency_key, @macro_id, @conversation_id, @actor_user_id, @result, @now)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: GetApplication :one
SELECT * FROM macro_applications WHERE tenant_id = @tenant_id AND idempotency_key = @idempotency_key;

-- name: PurgeApplications :execrows
DELETE FROM macro_applications WHERE tenant_id = @tenant_id AND created_at < @before;

-- name: ListTenantIDs :many
-- The companies, for the daily retention, which then works inside each one.
SELECT id FROM tenants ORDER BY id;

-- name: GetSignature :one
-- Spec 0080: the signature of @user_id in the company.
SELECT * FROM agent_signatures WHERE tenant_id = @tenant_id AND user_id = @user_id;

-- name: UpsertSignature :one
INSERT INTO agent_signatures (tenant_id, user_id, body, default_on, updated_at)
VALUES (@tenant_id, @user_id, @body, @default_on, @now)
ON CONFLICT (tenant_id, user_id) DO UPDATE SET body = EXCLUDED.body, default_on = EXCLUDED.default_on, updated_at = EXCLUDED.updated_at
RETURNING *;

-- name: DeleteSignature :exec
DELETE FROM agent_signatures WHERE tenant_id = @tenant_id AND user_id = @user_id;
