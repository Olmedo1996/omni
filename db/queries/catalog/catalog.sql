-- name: GetCatalogSettings :one
SELECT * FROM catalog_settings WHERE tenant_id = @tenant_id;

-- name: SaveCatalogSettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO catalog_settings (tenant_id, currency, version, updated_by, updated_at)
VALUES (@tenant_id, @currency, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET currency = EXCLUDED.currency, version = catalog_settings.version + 1,
    updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at
WHERE catalog_settings.version = @version
RETURNING *;

-- name: NextOrderNumber :one
-- The next order number of the company, taken under the row lock of the upsert.
INSERT INTO catalog_settings (tenant_id, next_number) VALUES (@tenant_id, 2)
ON CONFLICT (tenant_id) DO UPDATE SET next_number = catalog_settings.next_number + 1
RETURNING (next_number - 1)::bigint AS number;

-- name: CountProducts :one
SELECT count(*) FROM products WHERE tenant_id = @tenant_id;

-- name: ListProducts :many
-- A page by name; q matches the name or the code, active nil lists both.
SELECT * FROM products
WHERE tenant_id = @tenant_id
  AND (sqlc.narg(active)::boolean IS NULL OR active = sqlc.narg(active)::boolean)
  AND (@q::text = '' OR lower(name) LIKE '%' || lower(@q::text) || '%' OR lower(coalesce(sku, '')) LIKE '%' || lower(@q::text) || '%')
  AND (sqlc.narg(after_name)::text IS NULL OR (lower(name), id) > (sqlc.narg(after_name)::text, sqlc.narg(after_id)::uuid))
ORDER BY lower(name), id
LIMIT @max_rows;

-- name: GetProduct :one
SELECT * FROM products WHERE tenant_id = @tenant_id AND id = @id;

-- name: ProductsByIDs :many
SELECT * FROM products WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: InsertProduct :one
INSERT INTO products (id, tenant_id, name, sku, description, price_minor, active, created_at, updated_at)
VALUES (@id, @tenant_id, @name, sqlc.narg(sku), @description, @price_minor, @active, @now, @now)
RETURNING *;

-- name: UpdateProduct :one
-- No row: the version moved or the product is gone.
UPDATE products SET name = @name, sku = sqlc.narg(sku), description = @description, price_minor = @price_minor,
    active = @active, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE tenant_id = @tenant_id AND id = @id;

-- name: ConversationContact :one
SELECT contact_id FROM conversations WHERE tenant_id = @tenant_id AND id = @id;

-- name: InsertOrder :one
INSERT INTO orders (id, tenant_id, conversation_id, contact_id, number, currency, total_minor, payment_method, payment_url,
    created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @conversation_id, @contact_id, @number, @currency, @total_minor, @payment_method,
    sqlc.narg(payment_url), sqlc.narg(created_by), @now, @now)
RETURNING *;

-- name: InsertOrderLine :exec
INSERT INTO order_lines (tenant_id, order_id, position, kind, product_id, name, sku, unit_minor, quantity, amount_minor)
VALUES (@tenant_id, @order_id, @position, @kind, sqlc.narg(product_id), @name, sqlc.narg(sku), @unit_minor, @quantity, @amount_minor);

-- name: DeleteOrderLines :exec
DELETE FROM order_lines WHERE tenant_id = @tenant_id AND order_id = @order_id;

-- name: OrderLines :many
SELECT * FROM order_lines WHERE tenant_id = @tenant_id AND order_id = ANY(@order_ids::uuid[]) ORDER BY order_id, position;

-- name: GetOrder :one
SELECT * FROM orders WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockOrder :one
SELECT * FROM orders WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ConversationOrders :many
SELECT * FROM orders WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id ORDER BY created_at DESC, id DESC LIMIT 100;

-- name: ContactOrders :many
SELECT * FROM orders WHERE tenant_id = @tenant_id AND contact_id = @contact_id ORDER BY created_at DESC, id DESC LIMIT 100;

-- name: UpdateOrderDraft :one
-- New lines, total and payment: the order goes back to draft.
UPDATE orders SET status = 'draft', total_minor = @total_minor, payment_method = @payment_method,
    payment_url = sqlc.narg(payment_url), version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkOrderSent :one
UPDATE orders SET status = 'sent', message_id = @message_id, sent_at = @now::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkOrderPaid :one
UPDATE orders SET status = 'paid', paid_at = @now::timestamptz, paid_by = sqlc.narg(paid_by), paid_note = sqlc.narg(paid_note),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkOrderCancelled :one
UPDATE orders SET status = 'cancelled', cancelled_at = @now::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;
