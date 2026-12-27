-- +goose Up
-- Spec 0060: the sales pipeline. Pipelines with their stages, deals of a contact (and maybe
-- the conversation they came from) that move through the stages, and the history of moves.

CREATE TABLE pipelines (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    currency    text        NOT NULL DEFAULT 'USD' CHECK (currency ~ '^[A-Z]{3}$'),
    is_default  boolean     NOT NULL DEFAULT false,
    position    integer     NOT NULL DEFAULT 0,
    archived_at timestamptz NULL,
    version     integer     NOT NULL DEFAULT 1,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id)
);
-- One default pipeline per company: two first visits at once create one.
CREATE UNIQUE INDEX pipelines_one_default ON pipelines (tenant_id) WHERE is_default AND archived_at IS NULL;
CREATE INDEX pipelines_by_position ON pipelines (tenant_id, position, created_at);
ALTER TABLE pipelines ENABLE ROW LEVEL SECURITY;
ALTER TABLE pipelines FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pipelines
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The columns of a pipeline. Kind open is a step of the sale; won and lost close it.
CREATE TABLE pipeline_stages (
    id          uuid        PRIMARY KEY,
    tenant_id   uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    pipeline_id uuid        NOT NULL,
    name        text        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60),
    kind        text        NOT NULL CHECK (kind IN ('open', 'won', 'lost')),
    probability integer     NOT NULL CHECK (probability BETWEEN 0 AND 100),
    position    integer     NOT NULL,
    archived_at timestamptz NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    UNIQUE (tenant_id, pipeline_id, id),
    FOREIGN KEY (tenant_id, pipeline_id) REFERENCES pipelines (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT pipeline_stages_closed_probability CHECK (
        (kind = 'won' AND probability = 100) OR (kind = 'lost' AND probability = 0) OR kind = 'open')
);
CREATE INDEX pipeline_stages_by_position ON pipeline_stages (tenant_id, pipeline_id, position);
ALTER TABLE pipeline_stages ENABLE ROW LEVEL SECURITY;
ALTER TABLE pipeline_stages FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON pipeline_stages
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- A sale in progress, won or lost. Its state is the kind of its stage; position orders the
-- cards of a column.
CREATE TABLE deals (
    id                uuid             PRIMARY KEY,
    tenant_id         uuid             NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    pipeline_id       uuid             NOT NULL,
    stage_id          uuid             NOT NULL,
    title             text             NOT NULL CHECK (char_length(title) BETWEEN 1 AND 200),
    contact_id        uuid             NOT NULL,
    conversation_id   uuid             NULL,
    owner_id          uuid             NULL,
    amount_cents      bigint           NOT NULL DEFAULT 0 CHECK (amount_cents BETWEEN 0 AND 10000000000000),
    expected_close_on date             NULL,
    notes             text             NOT NULL DEFAULT '' CHECK (char_length(notes) <= 5000),
    status            text             NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'won', 'lost')),
    lost_reason       text             NULL CHECK (lost_reason IS NULL OR char_length(lost_reason) BETWEEN 1 AND 200),
    position          double precision NOT NULL,
    closed_at         timestamptz      NULL,
    version           integer          NOT NULL DEFAULT 1,
    created_by        uuid             NULL REFERENCES users (id) ON DELETE SET NULL,
    created_at        timestamptz      NOT NULL DEFAULT now(),
    updated_at        timestamptz      NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, id),
    FOREIGN KEY (tenant_id, pipeline_id) REFERENCES pipelines (tenant_id, id) ON DELETE CASCADE,
    -- The stage is one of the deal's pipeline.
    FOREIGN KEY (tenant_id, pipeline_id, stage_id) REFERENCES pipeline_stages (tenant_id, pipeline_id, id),
    FOREIGN KEY (tenant_id, contact_id) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE SET NULL (conversation_id),
    -- An owner who leaves the company leaves the deal without one.
    FOREIGN KEY (tenant_id, owner_id) REFERENCES memberships (tenant_id, user_id) ON DELETE SET NULL (owner_id),
    CONSTRAINT deals_closed CHECK ((status = 'open') = (closed_at IS NULL)),
    CONSTRAINT deals_lost_reason CHECK ((status = 'lost') = (lost_reason IS NOT NULL))
);
CREATE INDEX deals_by_stage ON deals (tenant_id, stage_id, position, id);
CREATE INDEX deals_by_contact ON deals (tenant_id, contact_id, created_at DESC);
CREATE INDEX deals_by_conversation ON deals (tenant_id, conversation_id) WHERE conversation_id IS NOT NULL;
ALTER TABLE deals ENABLE ROW LEVEL SECURITY;
ALTER TABLE deals FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON deals
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The history of a deal: rows are only added.
CREATE TABLE deal_events (
    id         uuid        PRIMARY KEY,
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    deal_id    uuid        NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('created', 'moved', 'won', 'lost', 'reopened')),
    from_stage uuid        NULL,
    to_stage   uuid        NULL,
    actor_id   uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, deal_id) REFERENCES deals (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX deal_events_by_deal ON deal_events (tenant_id, deal_id, at);
ALTER TABLE deal_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE deal_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON deal_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE deal_events;
DROP TABLE deals;
DROP TABLE pipeline_stages;
DROP TABLE pipelines;
