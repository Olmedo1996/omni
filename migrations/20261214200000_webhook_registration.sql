-- +goose Up
-- Spec 0021 §6: the result of registering the inbox's webhook URL with the provider
-- (Telegram setWebhook). NULL state means pending: never tried with these credentials.
ALTER TABLE channel_connections
    ADD COLUMN webhook_state      text        NULL CHECK (webhook_state IN ('registered', 'failed')),
    ADD COLUMN webhook_state_code text        NULL CHECK (webhook_state_code ~ '^[a-z][a-z0-9_]{0,63}$'),
    ADD COLUMN webhook_state_at   timestamptz NULL;

-- IS NOT DISTINCT FROM keeps the CHECK from turning NULL (and passing) when the state is NULL.
ALTER TABLE channel_connections ADD CONSTRAINT channel_connections_webhook_state_shape CHECK (
    (webhook_state IS NULL AND webhook_state_code IS NULL AND webhook_state_at IS NULL)
    OR (webhook_state IS NOT DISTINCT FROM 'registered' AND webhook_state_code IS NULL AND webhook_state_at IS NOT NULL)
    OR (webhook_state IS NOT DISTINCT FROM 'failed' AND webhook_state_code IS NOT NULL AND webhook_state_at IS NOT NULL)
);

-- +goose Down
ALTER TABLE channel_connections DROP CONSTRAINT channel_connections_webhook_state_shape;
ALTER TABLE channel_connections
    DROP COLUMN webhook_state_at,
    DROP COLUMN webhook_state_code,
    DROP COLUMN webhook_state;
