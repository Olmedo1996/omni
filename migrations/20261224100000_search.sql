-- Spec 0032: search of conversations, messages and contacts. Messages and attachment names
-- get a GIN expression index over a tsvector with a fixed configuration ('simple', no
-- stemming, so any language works) of the lower-case text without accents, led by the
-- company. The search repeats the same expression (omni_search_vector), so the index cannot
-- drift from the text, and no column is added that every message read would carry.
-- Contacts get trigram indexes on the same expressions their list already filters by, and
-- channel identifiers a prefix index.

-- +goose Up
-- Trusted extensions: the owner of the database creates them without a superuser.
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS unaccent;
CREATE EXTENSION IF NOT EXISTS btree_gin;

-- unaccent() is only STABLE (its dictionary could change), so it cannot feed a generated
-- column. With the dictionary named, the result depends on the text alone.
-- +goose StatementBegin
CREATE FUNCTION omni_unaccent(text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
AS $$ SELECT public.unaccent('public.unaccent'::regdictionary, $1) $$;
-- +goose StatementEnd

-- The one definition of the searchable text: the index and the queries both call it. Every
-- name inside is qualified: PostgreSQL 17+ builds indexes with a search_path of pg_catalog
-- only, so an unqualified call would not be found there.
-- +goose StatementBegin
CREATE FUNCTION omni_search_vector(text) RETURNS tsvector
LANGUAGE sql IMMUTABLE PARALLEL SAFE STRICT
AS $$ SELECT pg_catalog.to_tsvector('simple'::regconfig, public.omni_unaccent(pg_catalog.lower($1))) $$;
-- +goose StatementEnd

CREATE INDEX messages_search ON messages USING gin (tenant_id, omni_search_vector(body));
CREATE INDEX attachments_search ON attachments USING gin (tenant_id, omni_search_vector(filename))
    WHERE message_id IS NOT NULL;

-- The search filters contacts by these expressions with LIKE; email and phone are the same
-- expressions the contact list (spec 0007) uses, so it gets faster too.
CREATE INDEX contacts_name_trgm ON contacts USING gin (tenant_id, omni_unaccent(lower(name)) gin_trgm_ops);
CREATE INDEX contacts_email_trgm ON contacts USING gin (tenant_id, email gin_trgm_ops);
CREATE INDEX contacts_phone_trgm ON contacts USING gin (tenant_id, phone gin_trgm_ops);
CREATE INDEX contact_identities_external_prefix ON contact_identities (tenant_id, external_id text_pattern_ops);

-- +goose Down
-- The extensions stay: other objects (or the development init) may use them.
DROP INDEX contact_identities_external_prefix;
DROP INDEX contacts_phone_trgm;
DROP INDEX contacts_email_trgm;
DROP INDEX contacts_name_trgm;
DROP INDEX attachments_search;
DROP INDEX messages_search;
DROP FUNCTION omni_search_vector(text);
DROP FUNCTION omni_unaccent(text);
