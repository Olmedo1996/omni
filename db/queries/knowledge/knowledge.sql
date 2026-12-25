-- Spec 0041: the knowledge base. The embeddings (pgvector) are read and written by hand in
-- the repository: sqlc does not know the vector type.

-- name: CountSources :one
SELECT count(*) FROM knowledge_sources WHERE tenant_id = @tenant_id;

-- name: InsertSource :one
INSERT INTO knowledge_sources (id, tenant_id, kind, title, body, url, file_name, status, failure, fetched_at, version,
                               created_by, updated_by, created_at, updated_at)
VALUES (@id, @tenant_id, @kind, @title, @body, @url, @file_name, @status, sqlc.narg(failure), sqlc.narg(fetched_at), 1,
        sqlc.narg(created_by), sqlc.narg(updated_by), @now, @now)
RETURNING *;

-- name: GetSource :one
SELECT s.*,
       (SELECT count(*) FROM knowledge_chunks c WHERE c.tenant_id = s.tenant_id AND c.source_id = s.id)::int AS chunks,
       (SELECT count(*) FROM knowledge_chunks c WHERE c.tenant_id = s.tenant_id AND c.source_id = s.id
          AND c.embedding_model_id = sqlc.narg(model)::uuid)::int AS embedded
FROM knowledge_sources s
WHERE s.tenant_id = @tenant_id AND s.id = @id;

-- name: LockSource :one
SELECT * FROM knowledge_sources WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListSources :many
-- The body comes cut: a list shows its start only.
SELECT s.id, s.tenant_id, s.kind, s.title, left(s.body, 300)::text AS body, s.url, s.status, s.failure, s.fetched_at,
       s.version, s.created_by, s.updated_by, s.created_at, s.updated_at, s.file_name, s.public, s.category_id, s.slug,
       (SELECT count(*) FROM knowledge_chunks c WHERE c.tenant_id = s.tenant_id AND c.source_id = s.id)::int AS chunks,
       (SELECT count(*) FROM knowledge_chunks c WHERE c.tenant_id = s.tenant_id AND c.source_id = s.id
          AND c.embedding_model_id = sqlc.narg(model)::uuid)::int AS embedded
FROM knowledge_sources s
WHERE s.tenant_id = @tenant_id
  AND (sqlc.narg(kind)::text IS NULL OR s.kind = sqlc.narg(kind)::text)
  AND (sqlc.narg(status)::text IS NULL OR s.status = sqlc.narg(status)::text)
  AND (NOT @live::boolean OR s.status IN ('published', 'ready'))
  AND (sqlc.narg(category)::uuid IS NULL OR s.category_id = sqlc.narg(category)::uuid)
  AND (sqlc.narg(public)::boolean IS NULL OR s.public = sqlc.narg(public)::boolean)
  AND (sqlc.narg(contains)::text IS NULL
       OR omni_unaccent(lower(s.title)) LIKE omni_unaccent(lower(sqlc.narg(contains)::text))
       OR lower(s.url) LIKE lower(sqlc.narg(contains)::text)
       OR lower(s.file_name) LIKE lower(sqlc.narg(contains)::text))
ORDER BY s.updated_at DESC, s.id DESC
LIMIT 2000;

-- name: UpdateSource :one
UPDATE knowledge_sources
SET title = @title, body = @body, file_name = @file_name, status = @status, failure = sqlc.narg(failure), fetched_at = sqlc.narg(fetched_at),
    public = @public, category_id = sqlc.narg(category_id), slug = sqlc.narg(slug), previous_slug = sqlc.narg(previous_slug),
    updated_by = sqlc.narg(updated_by), updated_at = @now, version = version + 1
WHERE tenant_id = @tenant_id AND id = @id AND version = @version
RETURNING *;

-- name: DeleteSource :execrows
DELETE FROM knowledge_sources WHERE tenant_id = @tenant_id AND id = @id;

-- name: CountChunks :one
SELECT count(*) FROM knowledge_chunks WHERE tenant_id = @tenant_id AND source_id <> @except_source;

-- name: HasPendingChunks :one
-- Whether the company has chunks of live sources without an embedding of the model: the
-- sweep queues an embedding job only then.
SELECT EXISTS (
    SELECT 1 FROM knowledge_chunks c
    JOIN knowledge_sources s ON s.tenant_id = c.tenant_id AND s.id = c.source_id
    WHERE c.tenant_id = @tenant_id AND s.status IN ('published', 'ready')
      AND c.embedding_model_id IS DISTINCT FROM @model::uuid
)::boolean AS pending;

-- name: ReplaceChunks :exec
-- The chunks of a source become those given; a chunk whose text a previous chunk of the
-- source had keeps that chunk's embedding.
WITH old AS (
    DELETE FROM knowledge_chunks o WHERE o.tenant_id = @tenant_id AND o.source_id = @source_id
    RETURNING o.content_hash, o.embedding, o.embedding_model_id, o.embedded_at
)
INSERT INTO knowledge_chunks (id, tenant_id, source_id, source_version, position, content, content_hash,
                              embedding, embedding_model_id, embedded_at)
SELECT n.id, @tenant_id, @source_id, @source_version, n.position, n.content, n.hash, k.embedding,
       k.embedding_model_id, k.embedded_at
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@positions::int[]) AS position,
             unnest(@contents::text[]) AS content, unnest(@hashes::text[]) AS hash) AS n
LEFT JOIN LATERAL (SELECT old.embedding, old.embedding_model_id, old.embedded_at FROM old
                   WHERE old.content_hash = n.hash AND old.embedding_model_id IS NOT NULL LIMIT 1) k ON true;

-- name: ClaimChunks :many
-- Takes chunks of live sources without an embedding of the model, that no other job holds:
-- concurrent embedding jobs take different chunks (SKIP LOCKED), and a claim older than
-- stale counts as free.
WITH picked AS (
    SELECT c.id
    FROM knowledge_chunks c
    JOIN knowledge_sources s ON s.tenant_id = c.tenant_id AND s.id = c.source_id
    WHERE c.tenant_id = @tenant_id AND s.status IN ('published', 'ready')
      AND c.embedding_model_id IS DISTINCT FROM @model::uuid
      AND (c.claimed_at IS NULL OR c.claimed_at < @stale::timestamptz)
    ORDER BY c.source_id, c.position
    LIMIT sqlc.arg(max)
    FOR UPDATE OF c SKIP LOCKED
)
UPDATE knowledge_chunks k SET claimed_at = @now::timestamptz
FROM picked
WHERE k.tenant_id = @tenant_id AND k.id = picked.id
RETURNING k.id, k.content, k.content_hash;

-- name: ReleaseChunks :exec
-- Gives back chunks a job could not embed.
UPDATE knowledge_chunks SET claimed_at = NULL WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: TextSearch :many
-- Chunks of live sources by their words, the best ranked first.
WITH q AS (SELECT to_tsquery('simple'::regconfig, omni_unaccent(lower(@tsquery::text))) AS tsq)
SELECT c.id, c.source_id, s.kind, s.title, s.url, c.content, coalesce(s.slug, '')::text AS slug
FROM knowledge_chunks c
JOIN knowledge_sources s ON s.tenant_id = c.tenant_id AND s.id = c.source_id, q
WHERE c.tenant_id = @tenant_id AND s.status IN ('published', 'ready') AND omni_search_vector(c.content) @@ q.tsq
  AND (NOT @public_only::boolean OR (s.public AND s.status = 'published'))
ORDER BY ts_rank(omni_search_vector(c.content), q.tsq) DESC, c.id
LIMIT sqlc.arg(max);

-- name: ListTenantIDsWithChunks :many
-- Global (tenants has no RLS): the companies, which the sweep then visits one by one. Reading
-- knowledge_chunks here would see no row, since a transaction without a company sees none.
SELECT id FROM tenants ORDER BY id;
