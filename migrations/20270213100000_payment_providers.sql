-- +goose Up
-- Spec 0067 part 2: Mercado Pago and Stripe. The company connects its own account (the keys
-- sealed with the keyring), omni creates the payment link when it sends an order, and the
-- provider's signed notice marks the order paid.

-- One row per company and provider. The token in the notice address carries the company and
-- a secret whose SHA-256 is kept here, like the channel webhooks (spec 0008).
CREATE TABLE payment_providers (
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider           text        NOT NULL CHECK (provider IN ('mercadopago', 'stripe')),
    enabled            boolean     NOT NULL DEFAULT true,
    -- The API key or access token, and the secret that signs the notices.
    secret_enc         bytea       NOT NULL,
    webhook_secret_enc bytea       NOT NULL,
    key_id             smallint    NOT NULL,
    -- A few characters of the key to tell accounts apart, never enough to use it.
    secret_hint        text        NOT NULL CHECK (char_length(secret_hint) <= 12),
    webhook_token_enc  bytea       NOT NULL,
    webhook_token_hash bytea       NOT NULL UNIQUE,
    version            integer     NOT NULL DEFAULT 1,
    updated_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at         timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, provider)
);
ALTER TABLE payment_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_providers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payment_providers
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- An order can be charged through a provider. Its link and the provider's id of it are set
-- when the order is sent; a draft has neither.
ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('none', 'link', 'mercadopago', 'stripe'));
ALTER TABLE orders DROP CONSTRAINT orders_link_has_url;
-- payment_ref is omni's reference that the provider repeats in its notices (the order and the
-- version it was sent at); payment_link_id is the provider's id of the link, to expire it.
ALTER TABLE orders ADD COLUMN payment_ref text NULL CHECK (payment_ref IS NULL OR char_length(payment_ref) <= 200);
ALTER TABLE orders ADD COLUMN payment_link_id text NULL CHECK (payment_link_id IS NULL OR char_length(payment_link_id) <= 200);
ALTER TABLE orders ADD CONSTRAINT orders_link_has_url CHECK (
    (payment_method = 'none' AND payment_url IS NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method = 'link' AND payment_url IS NOT NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method IN ('mercadopago', 'stripe') AND (payment_url IS NULL) = (payment_ref IS NULL)
        AND (payment_ref IS NULL) = (payment_link_id IS NULL)));
-- A provider's link is https; only the fake of local trials (cmd/fakepay) serves http.
ALTER TABLE orders DROP CONSTRAINT orders_payment_url_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_url_check CHECK (payment_url IS NULL OR (char_length(payment_url) <= 2000
    AND (payment_url LIKE 'https://%' OR (payment_method IN ('mercadopago', 'stripe') AND payment_url LIKE 'http://%'))));
CREATE UNIQUE INDEX orders_payment_ref ON orders (tenant_id, payment_ref) WHERE payment_ref IS NOT NULL;

-- Every notice a provider sent for an order of the company, once per payment: a repeated
-- notice finds its row and changes nothing.
CREATE TABLE payment_events (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider    text        NOT NULL CHECK (provider IN ('mercadopago', 'stripe')),
    payment_id  text        NOT NULL CHECK (char_length(payment_id) BETWEEN 1 AND 200),
    order_id    uuid        NULL,
    -- applied: it marked the order paid; ignored: not paid yet, or for a link the order no
    -- longer has, or for another amount.
    outcome     text        NOT NULL CHECK (outcome IN ('applied', 'ignored')),
    reason      text        NULL CHECK (reason IS NULL OR reason IN ('not_paid', 'stale_link', 'amount_mismatch', 'order_closed', 'unknown_order')),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, provider, payment_id),
    FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id) ON DELETE SET NULL (order_id)
);
ALTER TABLE payment_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payment_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE payment_events;
UPDATE orders SET payment_method = 'none', payment_url = NULL, payment_ref = NULL, payment_link_id = NULL WHERE payment_method IN ('mercadopago', 'stripe');
ALTER TABLE orders DROP CONSTRAINT orders_link_has_url;
ALTER TABLE orders DROP CONSTRAINT orders_payment_url_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_url_check CHECK (payment_url IS NULL OR (char_length(payment_url) <= 2000 AND payment_url LIKE 'https://%'));
DROP INDEX orders_payment_ref;
ALTER TABLE orders DROP COLUMN payment_link_id;
ALTER TABLE orders DROP COLUMN payment_ref;
ALTER TABLE orders ADD CONSTRAINT orders_link_has_url CHECK ((payment_method = 'link') = (payment_url IS NOT NULL));
ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check CHECK (payment_method IN ('none', 'link'));
DROP TABLE payment_providers;
