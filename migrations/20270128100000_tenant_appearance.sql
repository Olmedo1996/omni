-- Spec 0057: the look a company gives Omni for its people. Null colour and the default radius
-- and size are Omni's own theme. Its own version, so that saving the look and the general
-- settings at the same time do not conflict.

-- +goose Up
ALTER TABLE tenants
    ADD COLUMN primary_color      text CHECK (primary_color ~ '^#[0-9a-f]{6}$'),
    ADD COLUMN ui_radius          text NOT NULL DEFAULT 'medium'
        CHECK (ui_radius IN ('square', 'soft', 'medium', 'round')),
    ADD COLUMN ui_font_size       text NOT NULL DEFAULT 'normal'
        CHECK (ui_font_size IN ('small', 'normal', 'large')),
    ADD COLUMN appearance_version int  NOT NULL DEFAULT 1;

-- +goose Down
ALTER TABLE tenants
    DROP COLUMN appearance_version,
    DROP COLUMN ui_font_size,
    DROP COLUMN ui_radius,
    DROP COLUMN primary_color;
