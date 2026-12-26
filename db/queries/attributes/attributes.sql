-- name: ListDefinitions :many
SELECT * FROM attribute_definitions
WHERE tenant_id = @tenant_id AND (sqlc.narg('model')::text IS NULL OR model = sqlc.narg('model')::text)
ORDER BY model, lower(name), id;

-- name: DefinitionsOfModelForShare :many
-- The definitions a change of values is checked against, read FOR SHARE so that a deletion or
-- an option removal waits for the change (spec 0038 §6).
SELECT * FROM attribute_definitions
WHERE tenant_id = @tenant_id AND model = @model
ORDER BY key
FOR SHARE;

-- name: GetDefinition :one
SELECT * FROM attribute_definitions WHERE tenant_id = @tenant_id AND id = @id;

-- name: GetDefinitionForUpdate :one
SELECT * FROM attribute_definitions WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: CountDefinitions :one
SELECT count(*) FROM attribute_definitions WHERE tenant_id = @tenant_id AND model = @model;

-- name: InsertDefinition :one
INSERT INTO attribute_definitions (id, tenant_id, model, key, name, type, description, options, required_to_resolve,
                                   resolve_inbox_ids, created_at, updated_at)
VALUES (@id, @tenant_id, @model, @key, @name, @type, @description, @options, @required_to_resolve,
        @resolve_inbox_ids::uuid[], @now, @now)
ON CONFLICT ON CONSTRAINT attribute_definitions_key DO NOTHING
RETURNING *;

-- name: UpdateDefinition :one
UPDATE attribute_definitions
SET name = @name, description = @description, options = @options, required_to_resolve = @required_to_resolve,
    resolve_inbox_ids = @resolve_inbox_ids::uuid[], version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteDefinition :execrows
DELETE FROM attribute_definitions WHERE tenant_id = @tenant_id AND id = @id;

-- name: ExistsKey :one
SELECT EXISTS (SELECT 1 FROM attribute_definitions WHERE tenant_id = @tenant_id AND model = @model AND key = @key);
