-- Spec 0057 part 3: the company's logos (for light and dark backgrounds) and favicon. PNG,
-- JPEG or WebP up to 512 KB each, like the help center's logo; never SVG, which can carry
-- scripts. images_version changes with each image, so their addresses change and caches renew.

-- +goose Up
ALTER TABLE tenants
    ADD COLUMN logo_light      bytea CHECK (octet_length(logo_light) <= 524288),
    ADD COLUMN logo_light_type text  CHECK (logo_light_type IN ('image/png', 'image/jpeg', 'image/webp')),
    ADD COLUMN logo_dark       bytea CHECK (octet_length(logo_dark) <= 524288),
    ADD COLUMN logo_dark_type  text  CHECK (logo_dark_type IN ('image/png', 'image/jpeg', 'image/webp')),
    ADD COLUMN favicon         bytea CHECK (octet_length(favicon) <= 524288),
    ADD COLUMN favicon_type    text  CHECK (favicon_type IN ('image/png', 'image/jpeg', 'image/webp')),
    ADD COLUMN images_version  int   NOT NULL DEFAULT 1,
    ADD CONSTRAINT tenants_logo_light_typed CHECK ((logo_light IS NULL) = (logo_light_type IS NULL)),
    ADD CONSTRAINT tenants_logo_dark_typed CHECK ((logo_dark IS NULL) = (logo_dark_type IS NULL)),
    ADD CONSTRAINT tenants_favicon_typed CHECK ((favicon IS NULL) = (favicon_type IS NULL));

-- +goose Down
ALTER TABLE tenants
    DROP CONSTRAINT tenants_favicon_typed,
    DROP CONSTRAINT tenants_logo_dark_typed,
    DROP CONSTRAINT tenants_logo_light_typed,
    DROP COLUMN images_version,
    DROP COLUMN favicon_type,
    DROP COLUMN favicon,
    DROP COLUMN logo_dark_type,
    DROP COLUMN logo_dark,
    DROP COLUMN logo_light_type,
    DROP COLUMN logo_light;
