-- Every query filters by tenant_id even though RLS filters too.

-- name: AllocateSeq :one
-- Hands out the next position. The caller already holds the row lock (LockConversation,
-- ActiveForPair…), so two messages never get the same one.
UPDATE conversations
SET last_seq = last_seq + 1,
    last_incoming_seq = CASE WHEN @incoming::boolean THEN last_seq + 1 ELSE last_incoming_seq END,
    last_activity_at = CASE WHEN @touch::boolean THEN @now::timestamptz ELSE last_activity_at END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING last_seq;

-- name: InsertMessage :one
INSERT INTO messages (id, tenant_id, conversation_id, seq, direction, kind, body, sender_type, sender_id, sender_label,
                      client_message_id, connection_id, provider_message_id, delivery_status,
                      content_type, template_name, template_language, template_variables,
                      location_latitude, location_longitude, location_name, location_address, mention_ids, format,
                      reply_to_message_id, reply_to_provider_id, comment_reply, chosen_option_key, chosen_option_title,
                      redactions, created_at, updated_at)
VALUES (@id, @tenant_id, @conversation_id, @seq, @direction, @kind, @body, @sender_type, @sender_id, sqlc.narg(sender_label)::text,
        @client_message_id, @connection_id, @provider_message_id, @delivery_status,
        @content_type, @template_name, @template_language, @template_variables,
        sqlc.narg(location_latitude)::double precision, sqlc.narg(location_longitude)::double precision,
        sqlc.narg(location_name)::text, sqlc.narg(location_address)::text, sqlc.narg(mention_ids)::uuid[], @format,
        sqlc.narg(reply_to_message_id)::uuid, sqlc.narg(reply_to_provider_id)::text, sqlc.narg(comment_reply)::text,
        sqlc.narg(chosen_option_key)::text, sqlc.narg(chosen_option_title)::text, @redactions::text[], @now, @now)
RETURNING *;

-- name: MessageByClientID :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND client_message_id = @client_message_id;

-- name: MessageByProviderID :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND provider_message_id = @provider_message_id;

-- name: GetMessage :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND id = @id;

-- name: LockMessage :one
SELECT * FROM messages WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: ListMessages :many
-- Keyset on seq, newest first; @before = 0 starts from the latest.
SELECT * FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id
  AND (@before::bigint = 0 OR seq < @before::bigint)
ORDER BY seq DESC
LIMIT @page_size;

-- name: MarkDispatched :one
-- The provider accepted the message. Never moves a message that already advanced.
UPDATE messages
SET provider_message_id = @provider_message_id, connection_id = @connection_id,
    delivery_status = CASE WHEN delivery_status = 'pending' THEN 'sent' ELSE delivery_status END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: MarkFailed :exec
UPDATE messages SET delivery_status = 'failed', failure_code = @failure_code, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND delivery_status IN ('pending', 'unknown');

-- name: AdvanceDelivery :one
-- Delivery states only move forward: sent < delivered < read. failed applies before the
-- provider confirmed delivery: from pending, unknown and also sent, since a provider may
-- report the failure after accepting the message (spec 0020 §5.4). A late or repeated
-- state changes nothing (no row).
UPDATE messages
SET delivery_status = @status, failure_code = CASE WHEN @status::text = 'failed' THEN @failure_code ELSE failure_code END,
    updated_at = @now
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND provider_message_id = @provider_message_id
  AND direction = 'outgoing' AND kind = 'message'
  AND CASE WHEN @status::text = 'failed' THEN delivery_status IN ('pending', 'unknown', 'sent')
      ELSE (CASE delivery_status WHEN 'pending' THEN 0 WHEN 'unknown' THEN 0 WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 9 END)
         < (CASE @status::text WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 9 END)
  END
RETURNING *;

-- name: AdvanceDeliveryUpTo :many
-- Spec 0081: Messenger reports what the contact received or read up to a time, not per
-- message. Every message omni sent to the contact on the connection between @since and
-- @up_to moves forward to @status; states never go back, so a late or repeated report
-- changes nothing.
UPDATE messages m
SET delivery_status = @status, updated_at = @now
FROM conversations c
WHERE m.tenant_id = @tenant_id AND m.connection_id = @connection_id
  AND c.tenant_id = m.tenant_id AND c.id = m.conversation_id AND c.contact_id = @contact_id
  AND m.direction = 'outgoing' AND m.kind = 'message' AND m.provider_message_id IS NOT NULL
  AND m.created_at >= @since AND m.created_at <= @up_to
  AND (CASE m.delivery_status WHEN 'sent' THEN 1 WHEN 'delivered' THEN 2 ELSE 9 END)
      < (CASE @status::text WHEN 'delivered' THEN 2 WHEN 'read' THEN 3 ELSE 0 END)
RETURNING m.id;

-- name: SetMessagePricing :execrows
-- What the provider says a sent message costs. The last report wins (spec 0020 §5.4).
UPDATE messages SET pricing_category = @pricing_category, billable = @billable, updated_at = @now
WHERE tenant_id = @tenant_id AND connection_id = @connection_id AND provider_message_id = @provider_message_id
  AND direction = 'outgoing' AND kind = 'message';

-- name: MarkUnknown :exec
-- The provider may have taken the message but never said so (timeout after sending): it
-- is not retried on its own, because a retry could send it twice.
UPDATE messages SET delivery_status = 'unknown', updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND delivery_status = 'pending';

-- name: ReplaceUnsupported :one
-- A provider resends, with the same id, a message it first delivered as unsupported (spec
-- 0020 §5.3). Only an unsupported message is ever replaced.
UPDATE messages SET body = @body, content_type = @content_type,
    location_latitude = sqlc.narg(location_latitude)::double precision,
    location_longitude = sqlc.narg(location_longitude)::double precision,
    location_name = sqlc.narg(location_name)::text, location_address = sqlc.narg(location_address)::text,
    updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND content_type = 'unsupported'
RETURNING *;

-- name: SetMessageContentType :exec
-- An outgoing message takes the kind of its first file once the files are linked (spec 0029 §5.3).
UPDATE messages SET content_type = @content_type, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id;

-- name: LastIncomingMessage :one
-- Spec 0031: the latest message of the contact in the conversation.
SELECT * FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND sender_type = 'contact' AND kind = 'message'
ORDER BY seq DESC
LIMIT 1;

-- name: LastTeamMessageAt :one
-- Spec 0031: when somebody of the team last wrote to the contact (not notes).
SELECT created_at FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND direction = 'outgoing' AND kind = 'message'
  AND sender_type = 'user'
ORDER BY seq DESC
LIMIT 1;

-- name: WaitEpisodes :one
-- Spec 0052: where the open episodes of a conversation start (0 = none). no_team_reply is the
-- first message of the contact after the last answer of the team (a person, a rule or the
-- assistant); no_customer_reply is the first message of a person after the last one of the
-- contact. Notes do not count.
WITH lc AS (
    SELECT coalesce(max(seq), 0)::bigint AS s FROM messages
    WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND kind = 'message' AND direction = 'incoming'
), lt AS (
    SELECT coalesce(max(seq), 0)::bigint AS s FROM messages
    WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND kind = 'message' AND direction = 'outgoing'
      AND sender_type IN ('user', 'automation', 'assistant')
)
SELECT
    coalesce((SELECT min(m.seq) FROM messages m, lt
              WHERE m.tenant_id = @tenant_id AND m.conversation_id = @conversation_id AND m.kind = 'message'
                AND m.direction = 'incoming' AND m.seq > lt.s), 0)::bigint AS no_team_reply,
    coalesce((SELECT min(m.seq) FROM messages m, lc
              WHERE m.tenant_id = @tenant_id AND m.conversation_id = @conversation_id AND m.kind = 'message'
                AND m.direction = 'outgoing' AND m.sender_type = 'user' AND m.seq > lc.s), 0)::bigint AS no_customer_reply;

-- name: InsertMessageEmail :exec
-- The mail side of a message of an email inbox (spec 0035).
INSERT INTO message_emails (message_id, tenant_id, subject, from_address, from_name, to_addresses, cc_addresses, bcc_addresses,
    header_message_id, in_reply_to, reference_ids, sent_at, auto_reply, bounce, quote_previous, html, has_remote_images,
    list_unsubscribe, unsubscribe_page)
VALUES (@message_id, @tenant_id, @subject, @from_address, @from_name, @to_addresses::text[], @cc_addresses::text[], @bcc_addresses::text[],
    sqlc.narg(header_message_id), sqlc.narg(in_reply_to), @reference_ids::text[], sqlc.narg(sent_at), @auto_reply, @bounce, @quote_previous,
    sqlc.narg(html), @has_remote_images, sqlc.narg(list_unsubscribe), sqlc.narg(unsubscribe_page))
ON CONFLICT (message_id) DO NOTHING;

-- name: MessageEmails :many
-- Without the HTML: a list never carries it.
SELECT message_id, subject, from_address, from_name, to_addresses, cc_addresses, bcc_addresses, header_message_id, in_reply_to,
    reference_ids, sent_at, auto_reply, bounce, quote_previous, (html IS NOT NULL)::boolean AS has_html, has_remote_images,
    list_unsubscribe, unsubscribe_page
FROM message_emails
WHERE tenant_id = @tenant_id AND message_id = ANY(@ids::uuid[]);

-- name: MessageEmailHTML :one
SELECT m.conversation_id, e.html, e.has_remote_images
FROM message_emails e
JOIN messages m ON m.tenant_id = e.tenant_id AND m.id = e.message_id
WHERE e.tenant_id = @tenant_id AND e.message_id = @message_id;

-- name: LastIncomingEmail :one
-- The contact's latest mail of a conversation: what a reply answers.
SELECT e.message_id, e.subject, e.from_address, e.from_name, e.cc_addresses, e.header_message_id, e.reference_ids,
    m.body, m.created_at
FROM message_emails e
JOIN messages m ON m.tenant_id = e.tenant_id AND m.id = e.message_id
WHERE e.tenant_id = @tenant_id AND m.conversation_id = @conversation_id AND m.direction = 'incoming'
ORDER BY m.seq DESC
LIMIT 1;

-- name: MarkDeleted :one
-- The contact deleted a message at the provider (spec 0051 §5.3): its text goes, and the
-- message stays as deleted. Only a message of the contact is ever marked. Its last text is
-- kept for administrators in message_versions by the caller (spec 0055 §5).
UPDATE messages SET body = '', content_type = 'deleted',
    location_latitude = NULL, location_longitude = NULL, location_name = NULL, location_address = NULL,
    deleted_at = @now::timestamptz, deleted_by_contact = true, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND direction = 'incoming' AND deleted_at IS NULL
RETURNING *;

-- name: EditMessage :one
-- A new text, if the message is still at the version the edit read and not deleted.
-- redactions is the whole list (spec 0066): what the earlier texts had and what this one has.
UPDATE messages SET body = @body, format = @format, redactions = @redactions::text[], edit_version = edit_version + 1,
    edited_at = @now::timestamptz, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND edit_version = @edit_version AND deleted_at IS NULL
RETURNING *;

-- name: DeleteMessageContent :one
-- The team took the message back (spec 0055 §5): its text, place and earlier texts go, and
-- it stays as deleted with who and when. The caller removes its files.
UPDATE messages SET body = '', content_type = 'deleted',
    location_latitude = NULL, location_longitude = NULL, location_name = NULL, location_address = NULL,
    deleted_at = @now::timestamptz, deleted_by = sqlc.narg(deleted_by)::uuid, updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL
RETURNING *;

-- name: InsertMessageVersion :exec
INSERT INTO message_versions (id, tenant_id, message_id, body, format, retracted, created_at)
VALUES (@id, @tenant_id, @message_id, @body, @format, @retracted, @now);

-- name: MessageVersions :many
-- The earlier texts of a message, oldest first. Without admin, a text the contact took
-- back is left out.
SELECT id, body, format, retracted, created_at FROM message_versions
WHERE tenant_id = @tenant_id AND message_id = @message_id AND (@admin::boolean OR NOT retracted)
ORDER BY created_at, id;

-- name: DeleteMessageVersions :exec
DELETE FROM message_versions WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: QuotedMessages :many
-- What the quotes of a page of messages show (spec 0055): who wrote the quoted message and
-- its text. The excerpt is cut by the caller.
SELECT id, conversation_id, kind, direction, sender_type, sender_id, sender_label, body, content_type
FROM messages
WHERE tenant_id = @tenant_id AND id = ANY(@ids::uuid[]);

-- name: InsertMessageComment :exec
-- The post side of a comment (spec 0061); a webhook replay changes nothing.
INSERT INTO message_comments (message_id, tenant_id, post_ref, post_url, parent_ref)
VALUES (@message_id, @tenant_id, @post_ref, sqlc.narg(post_url), sqlc.narg(parent_ref))
ON CONFLICT (message_id) DO NOTHING;

-- name: MessageComments :many
SELECT message_id, post_ref, post_url, parent_ref, hidden, private_reply_message_id
FROM message_comments
WHERE tenant_id = @tenant_id AND message_id = ANY(@ids::uuid[]);

-- name: LockMessageComment :one
SELECT message_id, post_ref, post_url, parent_ref, hidden, private_reply_message_id
FROM message_comments
WHERE tenant_id = @tenant_id AND message_id = @message_id
FOR UPDATE;

-- name: ClaimPrivateReply :execrows
-- One private reply per comment (spec 0061 §6): the first claim wins.
UPDATE message_comments SET private_reply_message_id = @reply_id
WHERE tenant_id = @tenant_id AND message_id = @message_id AND private_reply_message_id IS NULL;

-- name: SetCommentHidden :execrows
UPDATE message_comments SET hidden = @hidden
WHERE tenant_id = @tenant_id AND message_id = @message_id AND hidden <> @hidden;


-- name: InsertMessageOptions :exec
-- The options of an outgoing message (spec 0062).
INSERT INTO message_options (message_id, tenant_id, items, list_button)
VALUES (@message_id, @tenant_id, @items, sqlc.narg(list_button));

-- name: MessageOptions :many
SELECT message_id, items, list_button, chosen_key, chosen_at
FROM message_options
WHERE tenant_id = @tenant_id AND message_id = ANY(@ids::uuid[]);

-- name: SetOptionsChosen :execrows
-- The option the contact chose last (spec 0062 §6): the caller holds the conversation lock.
UPDATE message_options SET chosen_key = @chosen_key, chosen_at = @chosen_at
WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: LastOutgoingMessage :one
-- The last message sent to the contact in the conversation (spec 0062 §4: a typed answer
-- counts for its options).
SELECT id, created_at FROM messages
WHERE tenant_id = @tenant_id AND conversation_id = @conversation_id AND direction = 'outgoing' AND kind = 'message'
ORDER BY seq DESC
LIMIT 1;

-- name: RedactMessage :one
-- A person hid data in the message by hand (spec 0066 §4.5): its new text and the whole list
-- of hidden kinds. edit_version moves on, so an edit read before fails with a conflict.
UPDATE messages SET body = @body, redactions = @redactions::text[], edit_version = edit_version + 1,
    updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: ClearMessageEmailHTML :exec
-- The HTML of a mail whose text was hidden by hand goes: the text is what stays.
UPDATE message_emails SET html = NULL, has_remote_images = false
WHERE tenant_id = @tenant_id AND message_id = @message_id;

-- name: ReviewMessages :many
-- A batch of the history review (spec 0066 §4.6): the next messages after a cursor, oldest id
-- first, held until the batch commits.
SELECT * FROM messages
WHERE tenant_id = @tenant_id AND (sqlc.narg(after)::uuid IS NULL OR id > sqlc.narg(after)::uuid)
ORDER BY id
LIMIT @max_rows
FOR UPDATE;

-- name: ReviewVersions :many
SELECT id, message_id, body FROM message_versions
WHERE tenant_id = @tenant_id AND message_id = ANY(@message_ids::uuid[])
FOR UPDATE;

-- name: ReviewEmails :many
SELECT message_id, subject, html FROM message_emails
WHERE tenant_id = @tenant_id AND message_id = ANY(@message_ids::uuid[])
FOR UPDATE;

-- name: SetReviewedBody :one
UPDATE messages SET body = @body, redactions = @redactions::text[], updated_at = @now::timestamptz
WHERE tenant_id = @tenant_id AND id = @id
RETURNING *;

-- name: SetReviewedVersion :exec
UPDATE message_versions SET body = @body WHERE tenant_id = @tenant_id AND id = @id;

-- name: SetReviewedEmail :exec
UPDATE message_emails SET subject = @subject, html = sqlc.narg(html)
WHERE tenant_id = @tenant_id AND message_id = @message_id;
