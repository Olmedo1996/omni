-- +goose Up
-- Spec 0067 part 1: the company's catalog (products in one currency), orders of a conversation
-- with a copy of their lines, and the timeline lines of an order sent, paid or cancelled.

-- One row per company: its currency and the next order number.
CREATE TABLE catalog_settings (
    tenant_id   uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    currency    text        NOT NULL DEFAULT 'ARS' CHECK (currency ~ '^[A-Z]{3}$'),
    next_number bigint      NOT NULL DEFAULT 1 CHECK (next_number >= 1),
    version     integer     NOT NULL DEFAULT 1,
    updated_by  uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at  timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE catalog_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON catalog_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE products (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    sku         text        NULL CHECK (sku IS NULL OR char_length(sku) BETWEEN 1 AND 60),
    description text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 1000),
    price_minor bigint      NOT NULL CHECK (price_minor BETWEEN 0 AND 1000000000000),
    active      boolean     NOT NULL DEFAULT true,
    version     integer     NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
-- A code is unique in the company, case aside.
CREATE UNIQUE INDEX products_sku ON products (tenant_id, lower(sku)) WHERE sku IS NOT NULL;
CREATE INDEX products_by_name ON products (tenant_id, lower(name), id);
ALTER TABLE products ENABLE ROW LEVEL SECURITY;
ALTER TABLE products FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON products
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE orders (
    id              uuid        PRIMARY KEY,
    tenant_id       uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    conversation_id uuid        NOT NULL,
    contact_id      uuid        NOT NULL,
    number          bigint      NOT NULL CHECK (number >= 1),
    status          text        NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'sent', 'paid', 'cancelled', 'expired')),
    currency        text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    total_minor     bigint      NOT NULL CHECK (total_minor BETWEEN 1 AND 100000000000000),
    payment_method  text        NOT NULL DEFAULT 'none' CHECK (payment_method IN ('none', 'link')),
    payment_url     text        NULL CHECK (payment_url IS NULL OR (char_length(payment_url) <= 2000 AND payment_url LIKE 'https://%')),
    message_id      uuid        NULL,
    sent_at         timestamptz NULL,
    paid_at         timestamptz NULL,
    paid_by         uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    paid_note       text        NULL CHECK (paid_note IS NULL OR char_length(paid_note) BETWEEN 1 AND 500),
    cancelled_at    timestamptz NULL,
    created_by      uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    version         integer     NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, number),
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE SET NULL (message_id),
    CONSTRAINT orders_link_has_url CHECK ((payment_method = 'link') = (payment_url IS NOT NULL)),
    CONSTRAINT orders_paid CHECK ((status = 'paid') = (paid_at IS NOT NULL))
);
CREATE INDEX orders_by_conversation ON orders (tenant_id, conversation_id, created_at DESC);
CREATE INDEX orders_by_contact ON orders (tenant_id, contact_id, created_at DESC);
ALTER TABLE orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE orders FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON orders
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The lines of an order, copied when it is saved: a product that changes later leaves them.
CREATE TABLE order_lines (
    tenant_id    uuid    NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    order_id     uuid    NOT NULL,
    position     integer NOT NULL CHECK (position BETWEEN 0 AND 49),
    kind         text    NOT NULL CHECK (kind IN ('product', 'shipping', 'discount')),
    product_id   uuid    NULL,
    name         text    NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    sku          text    NULL,
    unit_minor   bigint  NOT NULL CHECK (unit_minor BETWEEN 0 AND 1000000000000),
    quantity     integer NOT NULL CHECK (quantity BETWEEN 1 AND 9999),
    amount_minor bigint  NOT NULL,
    PRIMARY KEY (tenant_id, order_id, position),
    FOREIGN KEY (tenant_id, order_id) REFERENCES orders (tenant_id, id) ON DELETE CASCADE,
    -- A deleted product leaves the line with its copy.
    FOREIGN KEY (tenant_id, product_id) REFERENCES products (tenant_id, id) ON DELETE SET NULL (product_id)
);
ALTER TABLE order_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE order_lines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON order_lines
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled'));

-- +goose Down
DELETE FROM conversation_events WHERE kind IN ('order_sent', 'order_paid', 'order_cancelled');
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action'));
DROP TABLE order_lines;
DROP TABLE orders;
DROP TABLE products;
DROP TABLE catalog_settings;
