-- Spec 0065: safe automatic contact unification.
--
-- contacts.phone_key: the comparable form of the phone (one mobile written in two ways has one
--   key). A trigger keeps it from the phone, and a unique index makes "one contact per phone"
--   hold for every form of a number. Contacts that already shared a key keep their phone:
--   only the oldest one gets the key, and the others become possible duplicates.
-- contacts.proved_phone / proved_email / proved_by: the value a channel proved (WhatsApp, the
--   site's signed claims). A mark counts only while it equals the current value.
-- contact_duplicates: pairs of contacts that share a phone or an email, open, dismissed or merged.
-- contact_settings: per company, whether proved pairs are merged without a person.
-- contact_merges.actor_user_id becomes NULL for merges omni made (automatic = true).

-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION contact_phone_key(p text) RETURNS text
LANGUAGE plpgsql IMMUTABLE PARALLEL SAFE STRICT
AS $$
DECLARE
    d    text := pg_catalog.substr(p, 2);
    hits integer := 0;
    a    integer;
    key  text;
BEGIN
    -- Brazil: an old eight-digit mobile (6 to 9 first) gained a 9 after the area code.
    IF d ~ '^55[1-9][0-9][6-9][0-9]{7}$' THEN
        RETURN '+55' || pg_catalog.substr(d, 3, 2) || '9' || pg_catalog.substr(d, 5);
    END IF;
    -- Mexico: WhatsApp's 1 after 52 on the 13-digit form.
    IF d ~ '^521[0-9]{10}$' THEN
        RETURN '+52' || pg_catalog.substr(d, 4);
    END IF;
    -- Argentina: a mobile written with 15 after the area code (2, 3 or 4 digits) is 549 +
    -- area + number. When the 15 fits more than one area length, the number stays as it is.
    IF d ~ '^54[1-3][0-9]{11}$' THEN
        FOR a IN 2..4 LOOP
            IF pg_catalog.substr(d, 3 + a, 2) = '15' THEN
                hits := hits + 1;
                key := '+549' || pg_catalog.substr(d, 3, a) || pg_catalog.substr(d, 5 + a);
            END IF;
        END LOOP;
        IF hits = 1 THEN
            RETURN key;
        END IF;
    END IF;
    RETURN p;
END
$$;
-- +goose StatementEnd

ALTER TABLE contacts ADD COLUMN phone_key text NULL;
ALTER TABLE contacts ADD COLUMN proved_phone text NULL;
ALTER TABLE contacts ADD COLUMN proved_email text NULL;
ALTER TABLE contacts ADD COLUMN proved_by text[] NOT NULL DEFAULT '{}';
ALTER TABLE contacts ADD CONSTRAINT contacts_proved_by CHECK (proved_by <@ ARRAY['whatsapp', 'site']);

-- +goose StatementBegin
CREATE FUNCTION contacts_set_phone_key() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    -- Only when the phone changes: a contact left without a key by this migration keeps
    -- saving its other fields.
    IF TG_OP = 'INSERT' OR NEW.phone IS DISTINCT FROM OLD.phone THEN
        NEW.phone_key := public.contact_phone_key(NEW.phone);
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER contacts_phone_key BEFORE INSERT OR UPDATE ON contacts
    FOR EACH ROW EXECUTE FUNCTION contacts_set_phone_key();

CREATE TABLE contact_duplicates (
    id           uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    contact_low  uuid        NOT NULL,
    contact_high uuid        NOT NULL,
    reason       text        NOT NULL CHECK (reason IN ('phone', 'email')),
    -- The shared value, as the newer contact had it when the pair was noted.
    value        text        NOT NULL CHECK (char_length(value) BETWEEN 1 AND 254),
    source       text        NOT NULL CHECK (source IN ('channel', 'ai', 'widget', 'agent', 'scan')),
    -- What proved the value on the contact that could not take it (NULL: only written). The
    -- other contact holds the value and carries its own mark.
    value_proved_by text     NULL CHECK (value_proved_by IN ('whatsapp', 'site')),
    state        text        NOT NULL DEFAULT 'open' CHECK (state IN ('open', 'dismissed', 'merged')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    decided_at   timestamptz NULL,
    decided_by   uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    FOREIGN KEY (tenant_id, contact_low) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE,
    FOREIGN KEY (tenant_id, contact_high) REFERENCES contacts (tenant_id, id) ON DELETE CASCADE,
    CONSTRAINT contact_duplicates_order CHECK (contact_low < contact_high),
    CONSTRAINT contact_duplicates_decided CHECK ((state = 'open') = (decided_at IS NULL)),
    UNIQUE (tenant_id, contact_low, contact_high)
);
CREATE INDEX contact_duplicates_open ON contact_duplicates (tenant_id, created_at DESC, id) WHERE state = 'open';
CREATE INDEX contact_duplicates_high ON contact_duplicates (tenant_id, contact_high);
-- The daily job deletes decided pairs after 365 days.
CREATE INDEX contact_duplicates_decided_at ON contact_duplicates (decided_at) WHERE state <> 'open';

ALTER TABLE contact_duplicates ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_duplicates FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_duplicates
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

CREATE TABLE contact_settings (
    tenant_id  uuid        PRIMARY KEY REFERENCES tenants (id) ON DELETE CASCADE,
    auto_merge boolean     NOT NULL DEFAULT false,
    version    integer     NOT NULL DEFAULT 1,
    updated_by uuid        NULL REFERENCES users (id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE contact_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE contact_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON contact_settings
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE contact_merges ALTER COLUMN actor_user_id DROP NOT NULL;
ALTER TABLE contact_merges ADD COLUMN automatic boolean NOT NULL DEFAULT false;
ALTER TABLE contact_merges ADD CONSTRAINT contact_merges_actor CHECK (automatic OR actor_user_id IS NOT NULL);

-- The keys of the contacts that exist: the oldest contact of each key gets it.
WITH keyed AS (
    SELECT id, public.contact_phone_key(phone) AS k,
           row_number() OVER (PARTITION BY tenant_id, public.contact_phone_key(phone) ORDER BY created_at, id) AS n
    FROM contacts WHERE phone IS NOT NULL
)
UPDATE contacts c SET phone_key = keyed.k FROM keyed WHERE c.id = keyed.id AND keyed.n = 1;

CREATE UNIQUE INDEX contacts_unique_phone_key ON contacts (tenant_id, phone_key) WHERE phone_key IS NOT NULL;

-- The others are possible duplicates of the one that got the key.
INSERT INTO contact_duplicates (tenant_id, contact_low, contact_high, reason, value, source)
SELECT o.tenant_id, LEAST(o.id, k.id), GREATEST(o.id, k.id), 'phone', o.phone, 'scan'
FROM contacts o
JOIN contacts k ON k.tenant_id = o.tenant_id AND k.phone_key = public.contact_phone_key(o.phone)
WHERE o.phone IS NOT NULL AND o.phone_key IS NULL AND o.id <> k.id
ON CONFLICT DO NOTHING;

-- A WhatsApp identity whose number is the contact's phone proves it.
UPDATE contacts c SET proved_phone = c.phone, proved_by = ARRAY['whatsapp']
FROM contact_identities i
JOIN channel_connections cc ON cc.tenant_id = i.tenant_id AND cc.id = i.connection_id
WHERE i.tenant_id = c.tenant_id AND i.contact_id = c.id AND cc.provider = 'whatsapp'
  AND c.phone IS NOT NULL AND c.phone = '+' || i.external_id;

-- +goose Down
ALTER TABLE contact_merges DROP CONSTRAINT contact_merges_actor;
ALTER TABLE contact_merges DROP COLUMN automatic;
DELETE FROM contact_merges WHERE actor_user_id IS NULL;
ALTER TABLE contact_merges ALTER COLUMN actor_user_id SET NOT NULL;
DROP TABLE contact_settings;
DROP TABLE contact_duplicates;
DROP TRIGGER contacts_phone_key ON contacts;
DROP FUNCTION contacts_set_phone_key();
DROP INDEX contacts_unique_phone_key;
ALTER TABLE contacts DROP CONSTRAINT contacts_proved_by;
ALTER TABLE contacts DROP COLUMN proved_by;
ALTER TABLE contacts DROP COLUMN proved_email;
ALTER TABLE contacts DROP COLUMN proved_phone;
ALTER TABLE contacts DROP COLUMN phone_key;
DROP FUNCTION contact_phone_key(text);
