-- Spec 0035: email channel (IMAP/SMTP).
--
-- email_mailboxes holds where the reading of each mailbox stands: the UIDVALIDITY of its INBOX
-- and the next UID to read (§6). A row is created by the email.poll job for every active email
-- connection; the job takes the rows that are due with FOR UPDATE SKIP LOCKED and moves
-- next_poll_at ahead as a lease before reading outside any transaction. The cursor only moves
-- in the same transaction as the receipts of the mail read.
--
-- message_emails holds what a message of an email inbox carries beyond its text: subject,
-- addresses, thread headers, whether it is an automatic reply or a bounce, and the sanitized
-- HTML (§5). It belongs to the conversations module, like messages.

-- +goose Up
CREATE TABLE email_mailboxes (
    connection_id    uuid        PRIMARY KEY,
    tenant_id        uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    uid_validity     bigint      NULL CHECK (uid_validity > 0),
    next_uid         bigint      NULL CHECK (next_uid > 0),
    next_poll_at     timestamptz NOT NULL DEFAULT now(),
    last_polled_at   timestamptz NULL,
    last_message_at  timestamptz NULL,
    login_failures   integer     NOT NULL DEFAULT 0 CHECK (login_failures >= 0),
    last_error       text        NULL CHECK (char_length(last_error) <= 64),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, connection_id) REFERENCES channel_connections (tenant_id, id) ON DELETE CASCADE,
    CHECK ((uid_validity IS NULL) = (next_uid IS NULL))
);
CREATE INDEX email_mailboxes_due ON email_mailboxes (tenant_id, next_poll_at);

CREATE TABLE message_emails (
    message_id         uuid        PRIMARY KEY,
    tenant_id          uuid        NOT NULL REFERENCES tenants (id) ON DELETE CASCADE,
    subject            text        NOT NULL DEFAULT '' CHECK (char_length(subject) <= 998),
    from_address       text        NOT NULL DEFAULT '' CHECK (char_length(from_address) <= 320),
    from_name          text        NOT NULL DEFAULT '' CHECK (char_length(from_name) <= 255),
    to_addresses       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(to_addresses) <= 50),
    cc_addresses       text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(cc_addresses) <= 50),
    bcc_addresses      text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(bcc_addresses) <= 50),
    header_message_id  text        NULL CHECK (char_length(header_message_id) BETWEEN 1 AND 998),
    in_reply_to        text        NULL CHECK (char_length(in_reply_to) BETWEEN 1 AND 998),
    reference_ids      text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(reference_ids) <= 100),
    sent_at            timestamptz NULL,
    auto_reply         boolean     NOT NULL DEFAULT false,
    bounce             boolean     NOT NULL DEFAULT false,
    quote_previous     boolean     NOT NULL DEFAULT false,
    html               text        NULL CHECK (octet_length(html) <= 1048576),
    has_remote_images  boolean     NOT NULL DEFAULT false,
    created_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (tenant_id, message_id) REFERENCES messages (tenant_id, id) ON DELETE CASCADE
);

ALTER TABLE email_mailboxes ENABLE ROW LEVEL SECURITY;
ALTER TABLE email_mailboxes FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON email_mailboxes
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

ALTER TABLE message_emails ENABLE ROW LEVEL SECURITY;
ALTER TABLE message_emails FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON message_emails
  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);

-- +goose Down
DROP TABLE message_emails;
DROP TABLE email_mailboxes;
