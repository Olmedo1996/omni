-- Spec 0049: the public help center over the knowledge base.

-- name: TenantInfo :one
-- Global table: the company's name and language, for the defaults and the pages.
SELECT name, default_locale FROM tenants WHERE id = @tenant_id;

-- name: GetHelpCenter :one
-- The settings without the logo's bytes.
SELECT tenant_id, enabled, slug, name, welcome, color, website_url, chat_inbox_id, noindex, logo_type, version,
       updated_by, updated_at
FROM help_centers WHERE tenant_id = @tenant_id;

-- name: InsertHelpCenter :one
-- The first save of a company; none when another save got there first.
INSERT INTO help_centers (tenant_id, enabled, slug, name, welcome, color, website_url, chat_inbox_id, noindex, version,
                          updated_by, updated_at)
VALUES (@tenant_id, @enabled, @slug, @name, @welcome, @color, @website_url, sqlc.narg(chat_inbox_id), @noindex, 1,
        sqlc.narg(updated_by), @now)
ON CONFLICT (tenant_id) DO NOTHING
RETURNING tenant_id, enabled, slug, name, welcome, color, website_url, chat_inbox_id, noindex, logo_type, version,
          updated_by, updated_at;

-- name: UpdateHelpCenter :one
UPDATE help_centers
SET enabled = @enabled, slug = @slug, name = @name, welcome = @welcome, color = @color, website_url = @website_url,
    chat_inbox_id = sqlc.narg(chat_inbox_id), noindex = @noindex, version = version + 1,
    updated_by = sqlc.narg(updated_by), updated_at = @now
WHERE tenant_id = @tenant_id AND version = @version
RETURNING tenant_id, enabled, slug, name, welcome, color, website_url, chat_inbox_id, noindex, logo_type, version,
          updated_by, updated_at;

-- name: SetHelpCenterLogo :execrows
UPDATE help_centers SET logo = sqlc.narg(logo), logo_type = sqlc.narg(logo_type), version = version + 1,
    updated_by = sqlc.narg(updated_by), updated_at = @now
WHERE tenant_id = @tenant_id;

-- name: GetHelpCenterLogo :one
SELECT logo, logo_type, updated_at FROM help_centers WHERE tenant_id = @tenant_id AND logo IS NOT NULL;

-- name: RetireHelpCenterAddresses :exec
-- The company's current address, if it is another one, redirects until expires_at.
UPDATE help_center_addresses SET expires_at = @expires_at::timestamptz
WHERE route_tenant_id = @tenant_id AND expires_at IS NULL AND slug <> @slug;

-- name: ClaimHelpCenterAddress :one
-- Takes slug as the company's address: a new one, one of its own old ones, or one whose
-- redirect of another company ran out. None when another company holds it.
INSERT INTO help_center_addresses (slug, route_tenant_id, expires_at)
VALUES (@slug, @tenant_id, NULL)
ON CONFLICT (slug) DO UPDATE SET route_tenant_id = EXCLUDED.route_tenant_id, expires_at = NULL
WHERE help_center_addresses.route_tenant_id = EXCLUDED.route_tenant_id
   OR (help_center_addresses.expires_at IS NOT NULL AND help_center_addresses.expires_at < @now::timestamptz)
RETURNING slug;

-- name: ResolveHelpCenterAddress :one
-- Global (no company yet): the company of an address and, for an old address, the current one.
SELECT a.route_tenant_id, a.expires_at, coalesce(cur.slug, '')::text AS current_slug
FROM help_center_addresses a
LEFT JOIN help_center_addresses cur ON cur.route_tenant_id = a.route_tenant_id AND cur.expires_at IS NULL
WHERE a.slug = @slug AND (a.expires_at IS NULL OR a.expires_at > @now::timestamptz);

-- name: PurgeHelpCenterAddresses :execrows
-- Global: old addresses whose redirect ran out.
DELETE FROM help_center_addresses WHERE expires_at IS NOT NULL AND expires_at < @now::timestamptz;

-- name: ListCategories :many
SELECT c.*,
       (SELECT count(*) FROM knowledge_sources s WHERE s.tenant_id = c.tenant_id AND s.category_id = c.id)::int AS sources
FROM knowledge_categories c
WHERE c.tenant_id = @tenant_id
ORDER BY c.position, c.name, c.id;

-- name: CountCategories :one
SELECT count(*) FROM knowledge_categories WHERE tenant_id = @tenant_id;

-- name: InsertCategory :one
INSERT INTO knowledge_categories (id, tenant_id, name, slug, description, position, version, created_at, updated_at)
VALUES (@id, @tenant_id, @name, @slug, @description,
        (SELECT coalesce(max(position) + 1, 0) FROM knowledge_categories WHERE tenant_id = @tenant_id), 1, @now, @now)
RETURNING *;

-- name: LockCategory :one
SELECT * FROM knowledge_categories WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: UpdateCategory :one
UPDATE knowledge_categories
SET name = @name, slug = @slug, description = @description, version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteCategory :execrows
DELETE FROM knowledge_categories WHERE tenant_id = @tenant_id AND id = @id;

-- name: OrderCategories :execrows
-- Positions follow the order of ids; ids of no category of the company are ignored.
UPDATE knowledge_categories c SET position = o.position, updated_at = @now
FROM (SELECT unnest(@ids::uuid[]) AS id, generate_series(0, cardinality(@ids::uuid[]) - 1) AS position) o
WHERE c.tenant_id = @tenant_id AND c.id = o.id;

-- name: SourceSlugTaken :one
SELECT EXISTS (SELECT 1 FROM knowledge_sources
               WHERE tenant_id = @tenant_id AND id <> @id AND (slug = @slug::text OR previous_slug = @slug::text));

-- name: CategorySlugTaken :one
SELECT EXISTS (SELECT 1 FROM knowledge_categories WHERE tenant_id = @tenant_id AND id <> @id AND slug = @slug);

-- name: PublicSources :many
-- What the help center shows: published public articles and FAQs, with the start of the text.
SELECT s.id, s.kind, s.title, s.slug, s.category_id, left(s.body, 400)::text AS excerpt, s.updated_at
FROM knowledge_sources s
WHERE s.tenant_id = @tenant_id AND s.public AND s.status = 'published' AND s.slug IS NOT NULL
  AND (sqlc.narg(category)::uuid IS NULL OR s.category_id = sqlc.narg(category)::uuid)
ORDER BY s.title, s.id
LIMIT 2000;

-- name: PublicSourceBySlug :one
-- One public article by its address or the one it had before.
SELECT s.id, s.kind, s.title, s.body, s.slug, s.category_id, s.updated_at, (s.slug = @slug::text)::boolean AS current
FROM knowledge_sources s
WHERE s.tenant_id = @tenant_id AND s.public AND s.status = 'published' AND (s.slug = @slug::text OR s.previous_slug = @slug::text)
ORDER BY (s.slug = @slug::text) DESC
LIMIT 1;

-- name: CategoryBySlug :one
SELECT * FROM knowledge_categories WHERE tenant_id = @tenant_id AND slug = @slug;

-- name: MostViewed :many
-- The public articles read by most readers since a day.
SELECT s.id, s.kind, s.title, s.slug, s.category_id, ''::text AS excerpt, s.updated_at
FROM knowledge_sources s
JOIN (SELECT d.source_id, count(*) AS readers FROM knowledge_daily_stats d
      WHERE d.tenant_id = @tenant_id AND d.day >= @since AND d.viewed GROUP BY d.source_id) v ON v.source_id = s.id
WHERE s.tenant_id = @tenant_id AND s.public AND s.status = 'published' AND s.slug IS NOT NULL
ORDER BY v.readers DESC, s.title
LIMIT sqlc.arg(max);

-- name: RecordView :exec
-- A reader's view of a day: one row however many times the page loads.
INSERT INTO knowledge_daily_stats (tenant_id, source_id, day, reader, viewed)
VALUES (@tenant_id, @source_id, @day, @reader, true)
ON CONFLICT (tenant_id, source_id, day, reader) DO UPDATE SET viewed = true WHERE NOT knowledge_daily_stats.viewed;

-- name: RecordVote :exec
-- A reader's vote of a day: voting again changes it.
INSERT INTO knowledge_daily_stats (tenant_id, source_id, day, reader, viewed, vote)
VALUES (@tenant_id, @source_id, @day, @reader, false, @vote::smallint)
ON CONFLICT (tenant_id, source_id, day, reader) DO UPDATE SET vote = EXCLUDED.vote;

-- name: SourceStats :many
-- Views and votes of a source per day since a day.
SELECT day, count(*) FILTER (WHERE viewed)::int AS views, count(*) FILTER (WHERE vote = 1)::int AS yes,
       count(*) FILTER (WHERE vote = -1)::int AS no
FROM knowledge_daily_stats
WHERE tenant_id = @tenant_id AND source_id = @source_id AND day >= @since
GROUP BY day
ORDER BY day;

-- name: PurgeStats :execrows
DELETE FROM knowledge_daily_stats WHERE tenant_id = @tenant_id AND day < @before;

