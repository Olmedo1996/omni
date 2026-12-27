-- Spec 0059 part 2: campaigns by email. A campaign is sent by WhatsApp (an approved template)
-- or by email (a subject and a Markdown body with the contact's data). Each recipient of an
-- email campaign gets its own unsubscribe link: only the SHA-256 of its token is kept, like
-- the satisfaction surveys (spec 0042). The mail carries the link in List-Unsubscribe too.

-- +goose Up
ALTER TABLE campaigns
    DROP CONSTRAINT campaigns_template_name_check,
    DROP CONSTRAINT campaigns_template_lang_check,
    ADD COLUMN channel       text NOT NULL DEFAULT 'whatsapp' CHECK (channel IN ('whatsapp', 'email')),
    ADD COLUMN email_subject text NOT NULL DEFAULT '' CHECK (char_length(email_subject) <= 255),
    ADD COLUMN email_body    text NOT NULL DEFAULT '' CHECK (char_length(email_body) <= 20000),
    ADD CONSTRAINT campaigns_message CHECK (
        (channel = 'whatsapp' AND char_length(template_name) BETWEEN 1 AND 512 AND char_length(template_lang) BETWEEN 2 AND 15)
        OR (channel = 'email' AND template_name = '' AND template_lang = '')
    );

ALTER TABLE campaign_recipients
    ADD COLUMN unsubscribe_token text NULL CHECK (unsubscribe_token IS NULL OR char_length(unsubscribe_token) = 64);
CREATE UNIQUE INDEX campaign_recipients_unsubscribe ON campaign_recipients (tenant_id, unsubscribe_token)
    WHERE unsubscribe_token IS NOT NULL;

-- A campaign mail's unsubscribe addresses: the one-click one (RFC 8058) sent in
-- List-Unsubscribe, and the page the link at its foot opens.
ALTER TABLE message_emails
    ADD COLUMN list_unsubscribe text NULL CHECK (list_unsubscribe IS NULL OR char_length(list_unsubscribe) BETWEEN 1 AND 2048),
    ADD COLUMN unsubscribe_page text NULL CHECK (unsubscribe_page IS NULL OR char_length(unsubscribe_page) BETWEEN 1 AND 2048);

-- +goose Down
ALTER TABLE message_emails DROP COLUMN unsubscribe_page, DROP COLUMN list_unsubscribe;
DROP INDEX campaign_recipients_unsubscribe;
ALTER TABLE campaign_recipients DROP COLUMN unsubscribe_token;
DELETE FROM campaigns WHERE channel = 'email';
ALTER TABLE campaigns
    DROP CONSTRAINT campaigns_message,
    DROP COLUMN email_body,
    DROP COLUMN email_subject,
    DROP COLUMN channel,
    ADD CONSTRAINT campaigns_template_name_check CHECK (char_length(template_name) BETWEEN 1 AND 512),
    ADD CONSTRAINT campaigns_template_lang_check CHECK (char_length(template_lang) BETWEEN 2 AND 15);
