-- Spec 0030: notifications for the people of a company. One notice per person and
-- conversation, updated with the latest event (§5.2); the preferences of each person by
-- reason and medium; the sound settings; and the browser push subscriptions. Every row
-- hangs from the membership, so leaving a company deletes them (§3). Notices never hold
-- the text of a message (§5.13).

-- +goose Up
CREATE TABLE notifications (
    id               uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id          uuid        NOT NULL,
    conversation_id  uuid        NOT NULL,
    inbox_id         uuid        NOT NULL,  -- of the conversation: lists filter by the inboxes the person sees
    reason           text        NOT NULL CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention')),
    count            integer     NOT NULL DEFAULT 1 CHECK (count >= 1),
    actor_type       text        NOT NULL CHECK (actor_type IN ('user', 'contact', 'system')),
    actor_id         uuid        NULL,
    last_event_id    uuid        NOT NULL,  -- the message or conversation event that last changed it
    last_seq         bigint      NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
    -- The person read the conversation up to here: a message event at or before it, arriving
    -- late (fan-outs run in parallel), does not open the notice again.
    read_seq         bigint      NOT NULL DEFAULT 0 CHECK (read_seq >= 0),
    read_at          timestamptz NULL,
    unread_since     timestamptz NOT NULL,
    emailed_at       timestamptz NULL,
    last_activity_at timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, user_id, conversation_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, conversation_id) REFERENCES conversations (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, inbox_id) REFERENCES inboxes (tenant_id, id) ON DELETE CASCADE
);
CREATE INDEX notifications_list ON notifications (tenant_id, user_id, last_activity_at DESC, id DESC);
CREATE INDEX notifications_unread ON notifications (tenant_id, user_id) WHERE read_at IS NULL;
CREATE INDEX notifications_conversation ON notifications (tenant_id, conversation_id);
CREATE INDEX notifications_old ON notifications (last_activity_at);

ALTER TABLE notifications ENABLE ROW LEVEL SECURITY;
ALTER TABLE notifications FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notifications
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The events already counted for each person (§6): fan-outs run in parallel and are retried,
-- so each event changes a notice once. Kept as long as the notices (§5.11).
CREATE TABLE notification_events (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    event_id   uuid        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, event_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX notification_events_old ON notification_events (created_at);
ALTER TABLE notification_events ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_events FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notification_events
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- Without a row a reason takes its default (spec 0030 §8).
CREATE TABLE notification_preferences (
    tenant_id  uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id    uuid        NOT NULL,
    reason     text        NOT NULL CHECK (reason IN ('assigned', 'new_message', 'new_conversation', 'mention')),
    in_app     boolean     NOT NULL,
    email      boolean     NOT NULL,
    push       boolean     NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id, reason),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
ALTER TABLE notification_preferences ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_preferences FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notification_preferences
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE notification_settings (
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id      uuid        NOT NULL,
    sound_mode   text        NOT NULL DEFAULT 'mine' CHECK (sound_mode IN ('off', 'mine', 'all')),
    sound_always boolean     NOT NULL DEFAULT false,
    updated_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, user_id),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
ALTER TABLE notification_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE notification_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON notification_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- A browser that receives the pushes of one person in one company. The endpoint and its
-- keys let anyone push to that browser, so they are stored encrypted (credcrypt); the hash
-- finds a repeated subscription. The id is derived from the company and the hash, so it
-- stays the same when the browser subscribes again (it is part of the encryption's AAD).
CREATE TABLE push_subscriptions (
    id            uuid        PRIMARY KEY,
    tenant_id     uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    user_id       uuid        NOT NULL,
    endpoint_hash bytea       NOT NULL CHECK (octet_length(endpoint_hash) = 32),
    secret        bytea       NOT NULL,  -- endpoint, p256dh and auth, encrypted
    key_id        smallint    NOT NULL,  -- the credcrypt key that encrypted it
    user_agent    text        NOT NULL DEFAULT '' CHECK (char_length(user_agent) <= 64),
    created_at    timestamptz NOT NULL DEFAULT now(),
    last_used_at  timestamptz NULL,
    UNIQUE (tenant_id, endpoint_hash),
    FOREIGN KEY (tenant_id, user_id) REFERENCES memberships (tenant_id, user_id) ON DELETE CASCADE
);
CREATE INDEX push_subscriptions_user ON push_subscriptions (tenant_id, user_id, created_at);
ALTER TABLE push_subscriptions ENABLE ROW LEVEL SECURITY;
ALTER TABLE push_subscriptions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON push_subscriptions
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- The people mentioned in a note (spec 0030 P2), at most 10.
ALTER TABLE messages ADD COLUMN mention_ids uuid[] NULL
    CHECK (mention_ids IS NULL OR cardinality(mention_ids) BETWEEN 1 AND 10);

-- +goose Down
ALTER TABLE messages DROP COLUMN mention_ids;
DROP TABLE push_subscriptions;
DROP TABLE notification_settings;
DROP TABLE notification_preferences;
DROP TABLE notification_events;
DROP TABLE notifications;
