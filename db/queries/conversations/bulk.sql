-- Bulk operations on conversations (spec 0026).

-- name: InsertBulkOperation :execrows
-- The operation row, created before any conversation is processed. A second request with
-- the same key changes nothing here and reads the row that exists.
INSERT INTO bulk_operations (id, tenant_id, idempotency_key, actor_user_id, action, request_hash, total, created_at)
VALUES (@id, @tenant_id, @idempotency_key, @actor_user_id, @action, @request_hash, @total, @created_at)
ON CONFLICT (tenant_id, idempotency_key) DO NOTHING;

-- name: GetBulkOperationByKey :one
SELECT id, actor_user_id, action, request_hash, total
FROM bulk_operations WHERE tenant_id = @tenant_id AND idempotency_key = @idempotency_key;

-- name: GetBulkItem :one
SELECT outcome FROM bulk_operation_items
WHERE tenant_id = @tenant_id AND operation_id = @operation_id AND conversation_id = @conversation_id;

-- name: InsertBulkItem :execrows
-- In the same transaction as the change of the conversation: both stay or neither does.
INSERT INTO bulk_operation_items (tenant_id, operation_id, conversation_id, outcome, created_at)
VALUES (@tenant_id, @operation_id, @conversation_id, @outcome, @created_at)
ON CONFLICT (tenant_id, operation_id, conversation_id) DO NOTHING;

-- name: PurgeBulkOperations :execrows
-- Their items go with them (ON DELETE CASCADE).
DELETE FROM bulk_operations WHERE tenant_id = @tenant_id AND created_at < @before;

-- name: ListTenantIDsForBulkPurge :many
-- The companies, for the daily retention, which then works inside each one.
SELECT id FROM tenants ORDER BY id;
