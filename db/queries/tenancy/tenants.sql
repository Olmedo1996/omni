-- tenants is global (no RLS): the use cases only read the active company, a company the
-- user is a member of, or the one they just created.

-- name: InsertTenant :exec
INSERT INTO tenants (id, name, default_locale, time_zone, created_by, created_at, updated_at)
VALUES (@id, @name, @default_locale, @time_zone, @created_by, @now::timestamptz, @now::timestamptz);

-- name: GetTenant :one
SELECT id, name, default_locale, time_zone, version
FROM tenants
WHERE id = $1;

-- name: LockTenant :one
-- Serializes the changes that could leave the company without an admin (spec §5).
-- NO KEY UPDATE still serializes the callers, but does not block the inserts of other tables
-- that reference the company (they take FOR KEY SHARE).
SELECT id FROM tenants WHERE id = $1 FOR NO KEY UPDATE;

-- name: UpdateTenant :one
-- Optimistic concurrency: no row when version changed since the client read it.
UPDATE tenants
SET name = @name, default_locale = @default_locale, time_zone = @time_zone,
    version = version + 1, updated_at = @now::timestamptz
WHERE id = @id AND version = @version
RETURNING id, name, default_locale, time_zone, version;

-- name: UpsertDevTenant :exec
-- DEVELOPMENT ONLY: the demo company with a fixed id (idempotent).
INSERT INTO tenants (id, name, created_by, created_at, updated_at)
VALUES (@id, @name, @created_by, @now::timestamptz, @now::timestamptz)
ON CONFLICT (id) DO NOTHING;

-- name: GetTenantAppearance :one
-- Spec 0057: the company's look, and which images it has (not the images).
SELECT primary_color, ui_radius, ui_font_size, appearance_version,
       (logo_light IS NOT NULL)::bool AS has_logo_light, (logo_dark IS NOT NULL)::bool AS has_logo_dark,
       (favicon IS NOT NULL)::bool AS has_favicon, images_version
FROM tenants
WHERE id = $1;

-- name: UpdateTenantAppearance :one
-- Optimistic concurrency: no row when the look changed since the client read it.
UPDATE tenants
SET primary_color = sqlc.narg(primary_color), ui_radius = @ui_radius, ui_font_size = @ui_font_size,
    appearance_version = appearance_version + 1, updated_at = @now::timestamptz
WHERE id = @id AND appearance_version = @version
RETURNING primary_color, ui_radius, ui_font_size, appearance_version,
          (logo_light IS NOT NULL)::bool AS has_logo_light, (logo_dark IS NOT NULL)::bool AS has_logo_dark,
          (favicon IS NOT NULL)::bool AS has_favicon, images_version;

-- name: GetTenantImage :one
-- One image of the company: logo_light, logo_dark or favicon. Null data: it has none.
SELECT (CASE @kind::text WHEN 'logo_light' THEN logo_light WHEN 'logo_dark' THEN logo_dark ELSE favicon END)::bytea AS data,
       COALESCE(CASE @kind::text WHEN 'logo_light' THEN logo_light_type WHEN 'logo_dark' THEN logo_dark_type ELSE favicon_type END, '')::text AS content_type
FROM tenants
WHERE id = @id;

-- name: SetTenantImage :execrows
-- Puts or (with null data) removes one image, and renews the images' addresses.
UPDATE tenants
SET logo_light      = CASE WHEN @kind::text = 'logo_light' THEN sqlc.narg(data)::bytea ELSE logo_light END,
    logo_light_type = CASE WHEN @kind::text = 'logo_light' THEN sqlc.narg(content_type)::text ELSE logo_light_type END,
    logo_dark       = CASE WHEN @kind::text = 'logo_dark' THEN sqlc.narg(data)::bytea ELSE logo_dark END,
    logo_dark_type  = CASE WHEN @kind::text = 'logo_dark' THEN sqlc.narg(content_type)::text ELSE logo_dark_type END,
    favicon         = CASE WHEN @kind::text = 'favicon' THEN sqlc.narg(data)::bytea ELSE favicon END,
    favicon_type    = CASE WHEN @kind::text = 'favicon' THEN sqlc.narg(content_type)::text ELSE favicon_type END,
    images_version  = images_version + 1, updated_at = @now::timestamptz
WHERE id = @id;
