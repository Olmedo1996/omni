-- Spec 0078: the person assigned to a conversation hears that an order of it was paid, and
-- an order sent with a payment link expires when the link's time is over.

-- +goose Up
ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder', 'order_paid'));
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder', 'order_paid'));

ALTER TABLE catalog_settings
    ADD COLUMN link_hours integer NOT NULL DEFAULT 72 CHECK (link_hours BETWEEN 1 AND 720);
ALTER TABLE orders ADD COLUMN expires_at timestamptz NULL;
-- The sweep looks only at sent orders whose time is over.
CREATE INDEX orders_due_to_expire ON orders (expires_at) WHERE status = 'sent' AND expires_at IS NOT NULL;

ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled', 'order_expired',
                    'call_started', 'call_ended', 'call_permission'));

-- +goose Down
DELETE FROM conversation_events WHERE kind = 'order_expired';
ALTER TABLE conversation_events DROP CONSTRAINT conversation_events_kind_check;
ALTER TABLE conversation_events ADD CONSTRAINT conversation_events_kind_check
    CHECK (kind IN ('created', 'reopened', 'resolved', 'claimed', 'assigned', 'transferred', 'unassigned', 'team_changed',
                    'macro_applied', 'auto_assigned', 'returned_to_queue', 'snoozed', 'automation_applied',
                    'sla_applied', 'sla_removed', 'sla_missed', 'attributes_changed',
                    'csat_sent', 'csat_not_sent', 'csat_received',
                    'assistant_started', 'assistant_handoff', 'assistant_stopped', 'tone_priority_raised',
                    'flow_started', 'flow_ended', 'assistant_action',
                    'order_sent', 'order_paid', 'order_cancelled',
                    'call_started', 'call_ended', 'call_permission'));
DROP INDEX orders_due_to_expire;
ALTER TABLE orders DROP COLUMN expires_at;
ALTER TABLE catalog_settings DROP COLUMN link_hours;
DELETE FROM notification_preferences WHERE reason = 'order_paid';
DELETE FROM notifications WHERE reason = 'order_paid';
ALTER TABLE notification_preferences DROP CONSTRAINT notification_preferences_reason_check;
ALTER TABLE notification_preferences ADD CONSTRAINT notification_preferences_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder'));
ALTER TABLE notifications DROP CONSTRAINT notifications_reason_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_reason_check
    CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention', 'sla_missed', 'reminder'));
