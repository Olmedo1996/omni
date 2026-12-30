-- +goose Up
-- Spec 0068: Bancard, Pagopar and dLocal Go, the providers of companies in Paraguay.

ALTER TABLE payment_providers DROP CONSTRAINT payment_providers_provider_check;
ALTER TABLE payment_providers ADD CONSTRAINT payment_providers_provider_check
    CHECK (provider IN ('mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo'));
-- Keys of the provider's test environment (Bancard and dLocal Go have their own address).
ALTER TABLE payment_providers ADD COLUMN test_mode boolean NOT NULL DEFAULT false;

ALTER TABLE payment_events DROP CONSTRAINT payment_events_provider_check;
ALTER TABLE payment_events ADD CONSTRAINT payment_events_provider_check
    CHECK (provider IN ('mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo'));

ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('none', 'link', 'mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo'));
ALTER TABLE orders DROP CONSTRAINT orders_link_has_url;
ALTER TABLE orders ADD CONSTRAINT orders_link_has_url CHECK (
    (payment_method = 'none' AND payment_url IS NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method = 'link' AND payment_url IS NOT NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method IN ('mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo') AND (payment_url IS NULL) = (payment_ref IS NULL)
        AND (payment_ref IS NULL) = (payment_link_id IS NULL)));
ALTER TABLE orders DROP CONSTRAINT orders_payment_url_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_url_check CHECK (payment_url IS NULL OR (char_length(payment_url) <= 2000
    AND (payment_url LIKE 'https://%'
         OR (payment_method IN ('mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo') AND payment_url LIKE 'http://%'))));

-- Every link omni created, so that a notice that carries only the provider's id of the
-- payment (Bancard's shop_process_id, Pagopar's hash, dLocal Go's id) finds its order, also
-- after the order got another link.
CREATE TABLE payment_links (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    provider   text        NOT NULL CHECK (provider IN ('mercadopago', 'stripe', 'bancard', 'pagopar', 'dlocalgo')),
    link_id    text        NOT NULL CHECK (char_length(link_id) BETWEEN 1 AND 200),
    order_id   uuid        NOT NULL,
    ref        text        NOT NULL CHECK (char_length(ref) <= 200),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, provider, link_id),
    FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX payment_links_order ON payment_links (tenant_id, order_id);
ALTER TABLE payment_links ENABLE ROW LEVEL SECURITY;
ALTER TABLE payment_links FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON payment_links
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Bancard (shop_process_id) and Pagopar (id_pedido_comercio) want a whole number of omni's
-- for every payment, unique for the account: one per link, never reused.
CREATE SEQUENCE payment_process_numbers AS bigint START 1000;

-- +goose Down
DROP SEQUENCE payment_process_numbers;
DROP TABLE payment_links;
DELETE FROM payment_events WHERE provider IN ('bancard', 'pagopar', 'dlocalgo');
DELETE FROM payment_providers WHERE provider IN ('bancard', 'pagopar', 'dlocalgo');
UPDATE orders SET payment_method = 'none', payment_url = NULL, payment_ref = NULL, payment_link_id = NULL
    WHERE payment_method IN ('bancard', 'pagopar', 'dlocalgo');
ALTER TABLE orders DROP CONSTRAINT orders_payment_url_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_url_check CHECK (payment_url IS NULL OR (char_length(payment_url) <= 2000
    AND (payment_url LIKE 'https://%' OR (payment_method IN ('mercadopago', 'stripe') AND payment_url LIKE 'http://%'))));
ALTER TABLE orders DROP CONSTRAINT orders_link_has_url;
ALTER TABLE orders ADD CONSTRAINT orders_link_has_url CHECK (
    (payment_method = 'none' AND payment_url IS NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method = 'link' AND payment_url IS NOT NULL AND payment_ref IS NULL AND payment_link_id IS NULL)
    OR (payment_method IN ('mercadopago', 'stripe') AND (payment_url IS NULL) = (payment_ref IS NULL)
        AND (payment_ref IS NULL) = (payment_link_id IS NULL)));
ALTER TABLE orders DROP CONSTRAINT orders_payment_method_check;
ALTER TABLE orders ADD CONSTRAINT orders_payment_method_check
    CHECK (payment_method IN ('none', 'link', 'mercadopago', 'stripe'));
ALTER TABLE payment_events DROP CONSTRAINT payment_events_provider_check;
ALTER TABLE payment_events ADD CONSTRAINT payment_events_provider_check CHECK (provider IN ('mercadopago', 'stripe'));
ALTER TABLE payment_providers DROP COLUMN test_mode;
ALTER TABLE payment_providers DROP CONSTRAINT payment_providers_provider_check;
ALTER TABLE payment_providers ADD CONSTRAINT payment_providers_provider_check CHECK (provider IN ('mercadopago', 'stripe'));
