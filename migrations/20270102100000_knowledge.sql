-- Spec 0041: the knowledge base of a company.
--
-- knowledge_sources: an article written in omni, a FAQ or one web page. Only published
--   articles and FAQs, and pages that were fetched, reach agents' searches and the AI.
-- knowledge_chunks: the pieces of a source that searches and the AI read, with their text
--   search vector (the same expression as spec 0032) and, when the company chose an embedding
--   model, their embedding. A chunk keeps the model it was embedded with: a new model leaves
--   it pending until the sweep embeds it again.

-- +goose Up
-- pgvector ships with the PostgreSQL image of omni (docker-compose and deploy/compose).
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE knowledge_sources (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    kind        text        NOT NULL CHECK (kind IN ('article', 'faq', 'page')),
    title       text        NOT NULL CHECK (char_length(title) BETWEEN 1 AND 500),
    body        text        NOT NULL DEFAULT '' CHECK (char_length(body) <= 100000),
    url         text        NOT NULL DEFAULT '' CHECK (char_length(url) <= 2000),
    status      text        NOT NULL CHECK (status IN ('draft', 'published', 'fetching', 'ready', 'failed')),
    -- Why a page could not be fetched, as a code (not_found, timeout, ...).
    failure     text        NULL CHECK (char_length(failure) <= 32),
    fetched_at  timestamptz NULL,
    version     integer     NOT NULL DEFAULT 1,
    created_by  uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_by  uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at  timestamptz NOT NULL,
    updated_at  timestamptz NOT NULL,
    UNIQUE (tenant_id, id),
    CHECK ((kind = 'page') = (url <> '')),
    CHECK (kind = 'page' OR status IN ('draft', 'published')),
    CHECK (kind <> 'page' OR status IN ('fetching', 'ready', 'failed'))
);
CREATE INDEX knowledge_sources_list ON knowledge_sources (tenant_id, kind, updated_at DESC, id DESC);
-- One page per address in a company.
CREATE UNIQUE INDEX knowledge_sources_url ON knowledge_sources (tenant_id, url) WHERE kind = 'page';

CREATE TABLE knowledge_chunks (
    id                 uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL,
    source_id          uuid        NOT NULL,
    -- The version of the source the chunk was cut from: a newer one replaces them all.
    source_version     integer     NOT NULL,
    position           integer     NOT NULL CHECK (position >= 0),
    content            text        NOT NULL CHECK (char_length(content) BETWEEN 1 AND 4000),
    content_hash       text        NOT NULL CHECK (char_length(content_hash) = 64),
    embedding          vector      NULL,
    embedding_model_id uuid        NULL,
    embedded_at        timestamptz NULL,
    -- When an embedding job took the chunk: two jobs never embed the same chunks, and a job
    -- that died leaves them to another after ten minutes.
    claimed_at         timestamptz NULL,
    FOREIGN KEY (tenant_id, source_id) REFERENCES knowledge_sources (tenant_id, id) ON DELETE CASCADE,
    CHECK ((embedding IS NULL) = (embedding_model_id IS NULL))
);
-- No unique position: replacing the chunks of a source deletes the old ones and inserts the new
-- ones in one statement (under the source's row lock), which a unique position could trip on.
CREATE INDEX knowledge_chunks_source ON knowledge_chunks (tenant_id, source_id, position);
CREATE INDEX knowledge_chunks_search ON knowledge_chunks USING gin (tenant_id, omni_search_vector(content));
-- What the sweep looks for: chunks without an embedding of the current model.
CREATE INDEX knowledge_chunks_model ON knowledge_chunks (tenant_id, embedding_model_id);

ALTER TABLE knowledge_sources ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_sources FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON knowledge_sources
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE knowledge_chunks ENABLE ROW LEVEL SECURITY;
ALTER TABLE knowledge_chunks FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON knowledge_chunks
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE knowledge_chunks;
DROP TABLE knowledge_sources;
