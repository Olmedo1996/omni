-- Spec 0047: the state of the operator checks of the installation and the last backup.
--
-- Global (ADR-0006): they describe the installation, not a company, and never hold data of
-- one. ops_status holds what backup.sh reports; ops_alerts the last state of each check and
-- when its last email went out.

-- +goose Up
CREATE TABLE ops_status (
    key        text        PRIMARY KEY CHECK (key IN ('backup')),
    value      jsonb       NOT NULL,
    updated_at timestamptz NOT NULL
);

CREATE TABLE ops_alerts (
    name         text        PRIMARY KEY CHECK (char_length(name) BETWEEN 1 AND 40),
    state        text        NOT NULL CHECK (state IN ('ok', 'failing')),
    detail       text        NOT NULL DEFAULT '' CHECK (char_length(detail) <= 500),
    since        timestamptz NOT NULL,
    last_sent_at timestamptz NULL
);

-- +goose Down
DROP TABLE ops_alerts;
DROP TABLE ops_status;
