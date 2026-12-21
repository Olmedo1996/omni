-- name: ListViews :many
-- The person's own views and the company's shared ones.
SELECT * FROM saved_views
WHERE tenant_id = @tenant_id AND type = @type AND (owner_user_id = @user_id OR owner_user_id IS NULL)
ORDER BY owner_user_id NULLS FIRST, lower(name), id;

-- name: GetView :one
SELECT * FROM saved_views WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetViewForUpdate :one
SELECT * FROM saved_views WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: CountPersonalViews :one
SELECT count(*) FROM saved_views WHERE tenant_id = @tenant_id AND owner_user_id = @user_id;

-- name: CountSharedViews :one
SELECT count(*) FROM saved_views WHERE tenant_id = @tenant_id AND owner_user_id IS NULL;

-- name: InsertView :one
-- No row: the name is taken.
INSERT INTO saved_views (id, tenant_id, owner_user_id, type, name, filter, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, sqlc.narg('owner_user_id'), @type, @name, @filter, @created_by, @now, @now)
ON CONFLICT DO NOTHING
RETURNING *;

-- name: UpdateView :one
UPDATE saved_views SET name = @name, filter = @filter, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DeleteView :execrows
DELETE FROM saved_views WHERE tenant_id = @tenant_id AND id = @id;
