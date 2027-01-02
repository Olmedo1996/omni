-- name: GetCatalogSettings :one
SELECT * FROM catalog_settings WHERE tenant_id = @tenant_id;

-- name: SaveCatalogSettings :one
-- No row: the version moved (409 version_conflict). Version 0 creates the row.
INSERT INTO catalog_settings (tenant_id, currency, link_hours, version, updated_by, updated_at)
VALUES (@tenant_id, @currency, @link_hours, 1, @updated_by, @now::timestamptz)
ON CONFLICT (tenant_id) DO UPDATE
SET currency = EXCLUDED.currency, link_hours = EXCLUDED.link_hours, version = catalog_settings.version + 1,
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
    payment_url = sqlc.narg(payment_url), payment_ref = NULL, payment_link_id = NULL, expires_at = NULL,
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: SetOrderPaymentLink :exec
-- The link a provider made for the order, set before the order is marked sent.
UPDATE orders SET payment_url = @payment_url, payment_ref = @payment_ref, payment_link_id = @payment_link_id
WHERE tenant_id = @tenant_id AND id = @id;

-- name: MarkOrderSent :one
UPDATE orders SET status = 'sent', message_id = @message_id, sent_at = @now::timestamptz, expires_at = sqlc.narg(expires_at),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: DueOrders :many
-- Spec 0078: the sent orders whose link's time is over, oldest first; one sweep at a time
-- takes each.
SELECT * FROM orders
WHERE tenant_id = @tenant_id AND status = 'sent' AND expires_at IS NOT NULL AND expires_at <= @now::timestamptz
ORDER BY expires_at
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- name: MarkOrderExpired :one
UPDATE orders SET status = 'expired', version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND status = 'sent'
RETURNING *;

-- name: CatalogTenantIDs :many
-- Every company (global transaction, for the sweep; tenants has no row level security).
SELECT id FROM tenants ORDER BY id;

-- name: MarkOrderPaid :one
UPDATE orders SET status = 'paid', paid_at = @now::timestamptz, paid_by = sqlc.narg(paid_by), paid_note = sqlc.narg(paid_note),
    version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkOrderCancelled :one
UPDATE orders SET status = 'cancelled', cancelled_at = @now::timestamptz, version = version + 1, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: PaymentProviders :many
SELECT * FROM payment_providers WHERE tenant_id = @tenant_id ORDER BY provider;

-- name: GetPaymentProvider :one
SELECT * FROM payment_providers WHERE tenant_id = @tenant_id AND provider = @provider;

-- name: PaymentProviderByToken :one
SELECT * FROM payment_providers WHERE tenant_id = @tenant_id AND webhook_token_hash = @webhook_token_hash;

-- name: InsertPaymentProvider :one
INSERT INTO payment_providers (tenant_id, provider, enabled, test_mode, secret_enc, webhook_secret_enc, key_id, secret_hint,
    webhook_token_enc, webhook_token_hash, updated_by, updated_at)
VALUES (@tenant_id, @provider, @enabled, @test_mode, @secret_enc, @webhook_secret_enc, @key_id, @secret_hint,
    @webhook_token_enc, @webhook_token_hash, sqlc.narg(updated_by), @now)
ON CONFLICT (tenant_id, provider) DO NOTHING
RETURNING *;

-- name: UpdatePaymentProvider :one
UPDATE payment_providers SET enabled = @enabled, test_mode = @test_mode, secret_enc = @secret_enc, webhook_secret_enc = @webhook_secret_enc,
    key_id = @key_id, secret_hint = @secret_hint, updated_by = sqlc.narg(updated_by), updated_at = @now,
    version = version + 1
WHERE tenant_id = @tenant_id AND provider = @provider AND version = @version
RETURNING *;

-- name: DeletePaymentProvider :execrows
DELETE FROM payment_providers WHERE tenant_id = @tenant_id AND provider = @provider AND version = @version;

-- name: OrderByPaymentRef :one
SELECT * FROM orders WHERE tenant_id = @tenant_id AND payment_ref = @payment_ref FOR UPDATE;

-- name: InsertPaymentEvent :one
-- A repeated notice of the same payment finds the row of the first and inserts nothing.
INSERT INTO payment_events (id, tenant_id, provider, payment_id, order_id, outcome, reason, created_at)
VALUES (@id, @tenant_id, @provider, @payment_id, sqlc.narg(order_id), @outcome, sqlc.narg(reason), @now)
ON CONFLICT (tenant_id, provider, payment_id) DO NOTHING
RETURNING id;

-- name: InsertPaymentLink :exec
-- Every link omni created; the same link again (an idempotent provider) is kept once.
INSERT INTO payment_links (tenant_id, provider, link_id, order_id, ref)
VALUES (@tenant_id, @provider, @link_id, @order_id, @ref)
ON CONFLICT (tenant_id, provider, link_id) DO NOTHING;

-- name: GetPaymentLink :one
SELECT order_id, ref FROM payment_links WHERE tenant_id = @tenant_id AND provider = @provider AND link_id = @link_id;

-- name: NextPaymentProcess :one
SELECT nextval('payment_process_numbers')::bigint;
