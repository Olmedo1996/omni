-- Spec 0048 §9: the assistant report counts the attentions that started in a range of days,
-- so it reads the assistant_started events of a company by time. The events table is read
-- per conversation everywhere else; this partial index serves only that report.

-- +goose Up
CREATE INDEX conversation_events_assistant_starts ON conversation_events (tenant_id, created_at)
    WHERE kind = 'assistant_started';

-- +goose Down
DROP INDEX conversation_events_assistant_starts;
