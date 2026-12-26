-- Spec 0032: search of conversations, messages and contacts. Read only. Every query names
-- the company and the inboxes the person may see (@inbox_ids), so a page is never cut
-- short by filtering afterwards in Go. RLS backs the company filter.

-- name: SetSearchTimeout :exec
-- Bounds every query of the transaction (§6). Local: it ends with the transaction.
SELECT set_config('statement_timeout', @value::text, true);

-- name: SearchMessages :many
-- @tsquery is built in Go from letters and digits only, joined with & and <-> (§5.1). A
-- message matches by its text, the name of one of its files or what the AI read from one (spec
-- 0054); each uses its GIN expression index (omni_search_vector, the same expression).
WITH q AS (
    SELECT to_tsquery('simple'::regconfig, omni_unaccent(lower(@tsquery::text))) AS tsq
), hits AS (
    SELECT m.id, NULL::text AS filename
    FROM messages m, q
    WHERE m.tenant_id = @tenant_id AND omni_search_vector(m.body) @@ q.tsq
    UNION ALL
    SELECT a.message_id, a.filename
    FROM attachments a, q
    WHERE a.tenant_id = @tenant_id AND a.message_id IS NOT NULL AND omni_search_vector(a.filename) @@ q.tsq
    UNION ALL
    -- Spec 0054: what was said in an audio or written in an image, once read by the AI.
    SELECT a.message_id, a.filename
    FROM ai_readings r
    JOIN attachments a ON a.tenant_id = r.tenant_id AND a.id = r.attachment_id, q
    WHERE r.tenant_id = @tenant_id AND r.status = 'done' AND a.message_id IS NOT NULL
      AND omni_search_vector(r.text) @@ q.tsq
), best AS (
    SELECT id, max(filename) AS filename FROM hits GROUP BY id
)
SELECT m.id, m.conversation_id, m.seq, m.kind, m.body, m.sender_type, m.sender_id, m.sender_label, m.created_at,
       c.number, c.inbox_id, c.status, c.contact_id, ct.name AS contact_name, COALESCE(b.filename, '')::text AS attachment_name
FROM best b
JOIN messages m ON m.tenant_id = @tenant_id AND m.id = b.id
JOIN conversations c ON c.tenant_id = m.tenant_id AND c.id = m.conversation_id
JOIN contacts ct ON ct.tenant_id = c.tenant_id AND ct.id = c.contact_id
WHERE c.inbox_id = ANY(@inbox_ids::uuid[])
  -- Spec 0056: the conversation scope of the person's custom role ('' or 'all' = no limit).
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (c.assignee_id IS NULL OR c.assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (c.assignee_id = @scope_user::uuid OR EXISTS (
            SELECT 1 FROM messages AS sm
            WHERE sm.tenant_id = c.tenant_id AND sm.sender_id = @scope_user::uuid
              AND sm.conversation_id = c.id AND sm.sender_type = 'user'))))
  AND m.sender_type <> 'system'
  AND (sqlc.narg('since')::timestamptz IS NULL OR m.created_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR m.created_at < sqlc.narg('until')::timestamptz)
  AND (cardinality(@statuses::text[]) = 0 OR c.status = ANY(@statuses::text[]))
  AND (sqlc.narg('sender')::text IS NULL OR CASE sqlc.narg('sender')::text
        WHEN 'contact' THEN m.sender_type = 'contact'
        WHEN 'agent' THEN m.sender_type = 'user' AND m.kind = 'message'
        WHEN 'automation' THEN m.sender_type = 'automation'
        WHEN 'note' THEN m.kind = 'note'
        ELSE false END)
  AND (sqlc.narg('agent_id')::uuid IS NULL OR (m.sender_type = 'user' AND m.sender_id = sqlc.narg('agent_id')::uuid))
  AND (NOT @after_set::bool OR (m.created_at, m.id) < (@after_at::timestamptz, @after_id::uuid))
ORDER BY m.created_at DESC, m.id DESC
LIMIT @lim;

-- name: SearchConversationByNumber :one
-- The exact number (#1532), only if it is in an inbox the person may see.
SELECT c.id, c.number, c.inbox_id, c.status, c.contact_id, c.assignee_id, c.last_activity_at, ct.name AS contact_name
FROM conversations c
JOIN contacts ct ON ct.tenant_id = c.tenant_id AND ct.id = c.contact_id
WHERE c.tenant_id = @tenant_id AND c.number = @number AND c.inbox_id = ANY(@inbox_ids::uuid[])
  -- Spec 0056: the conversation scope of the person's custom role ('' or 'all' = no limit). For
  -- 'participating', @wrote_in are the conversations where the person wrote: the query does not
  -- read messages, so a search of conversations never waits on that table.
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (c.assignee_id IS NULL OR c.assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (c.assignee_id = @scope_user::uuid OR c.id = ANY(@wrote_in::uuid[]))));

-- name: SearchConversations :many
-- Conversations whose contact matches: name (no accents), email, phone digits or a channel
-- identifier by prefix. Patterns come escaped for LIKE from Go (backslash); NULL skips.
SELECT c.id, c.number, c.inbox_id, c.status, c.contact_id, c.assignee_id, c.last_activity_at, ct.name AS contact_name
FROM conversations c
JOIN contacts ct ON ct.tenant_id = c.tenant_id AND ct.id = c.contact_id
WHERE c.tenant_id = @tenant_id
  AND c.inbox_id = ANY(@inbox_ids::uuid[])
  -- Spec 0056: the conversation scope of the person's custom role ('' or 'all' = no limit). For
  -- 'participating', @wrote_in are the conversations where the person wrote: the query does not
  -- read messages, so a search of conversations never waits on that table.
  AND (@scope::text IN ('', 'all')
       OR (@scope::text = 'unassigned_and_own' AND (c.assignee_id IS NULL OR c.assignee_id = @scope_user::uuid))
       OR (@scope::text = 'participating' AND (c.assignee_id = @scope_user::uuid OR c.id = ANY(@wrote_in::uuid[]))))
  AND c.contact_id IN (
      SELECT k.id FROM contacts k
      WHERE k.tenant_id = @tenant_id
        AND ((sqlc.narg('name_pattern')::text IS NOT NULL AND omni_unaccent(lower(k.name)) LIKE omni_unaccent(sqlc.narg('name_pattern')::text))
          OR (sqlc.narg('name_pattern')::text IS NOT NULL AND k.email LIKE sqlc.narg('name_pattern')::text)
          OR (sqlc.narg('phone_pattern')::text IS NOT NULL AND k.phone LIKE sqlc.narg('phone_pattern')::text))
      UNION
      SELECT i.contact_id FROM contact_identities i
      WHERE i.tenant_id = @tenant_id AND sqlc.narg('id_prefix')::text IS NOT NULL
        AND i.external_id LIKE sqlc.narg('id_prefix')::text
  )
  AND (sqlc.narg('since')::timestamptz IS NULL OR c.last_activity_at >= sqlc.narg('since')::timestamptz)
  AND (sqlc.narg('until')::timestamptz IS NULL OR c.last_activity_at < sqlc.narg('until')::timestamptz)
  AND (cardinality(@statuses::text[]) = 0 OR c.status = ANY(@statuses::text[]))
  AND (sqlc.narg('exclude')::uuid IS NULL OR c.id <> sqlc.narg('exclude')::uuid)
  AND (NOT @after_set::bool OR (c.last_activity_at, c.id) < (@after_at::timestamptz, @after_id::uuid))
ORDER BY c.last_activity_at DESC, c.id DESC
LIMIT @lim;

-- name: SearchContactsExact :many
-- First page only: contacts whose email or phone is exactly the search (§5.5).
SELECT c.id, c.name, c.email, c.phone, (c.blocked_at IS NOT NULL)::bool AS blocked,
       (SELECT count(*) FROM conversations v
        WHERE v.tenant_id = c.tenant_id AND v.contact_id = c.id AND v.inbox_id = ANY(@inbox_ids::uuid[]))::bigint AS conversations
FROM contacts c
WHERE c.tenant_id = @tenant_id AND c.deleted_at IS NULL
  AND ((sqlc.narg('email')::text IS NOT NULL AND c.email = sqlc.narg('email')::text)
    OR (sqlc.narg('phone')::text IS NOT NULL AND c.phone = sqlc.narg('phone')::text))
ORDER BY c.id
LIMIT 5;

-- name: SearchContacts :many
-- Contacts that match, named first by name without accents, then the unnamed ones. The
-- keyset is (unnamed, sort_key, id), computed by PostgreSQL so Go never re-sorts.
SELECT c.id, c.name, c.email, c.phone, (c.blocked_at IS NOT NULL)::bool AS blocked,
       (SELECT count(*) FROM conversations v
        WHERE v.tenant_id = c.tenant_id AND v.contact_id = c.id AND v.inbox_id = ANY(@inbox_ids::uuid[]))::bigint AS conversations,
       (c.name IS NULL)::bool AS unnamed, COALESCE(omni_unaccent(lower(c.name)), '')::text AS sort_key
FROM contacts c
WHERE c.tenant_id = @tenant_id AND c.deleted_at IS NULL
  AND ((sqlc.narg('name_pattern')::text IS NOT NULL AND omni_unaccent(lower(c.name)) LIKE omni_unaccent(sqlc.narg('name_pattern')::text))
    OR (sqlc.narg('name_pattern')::text IS NOT NULL AND c.email LIKE sqlc.narg('name_pattern')::text)
    OR (sqlc.narg('phone_pattern')::text IS NOT NULL AND c.phone LIKE sqlc.narg('phone_pattern')::text)
    OR c.id IN (SELECT i.contact_id FROM contact_identities i
                WHERE i.tenant_id = @tenant_id AND sqlc.narg('id_prefix')::text IS NOT NULL
                  AND i.external_id LIKE sqlc.narg('id_prefix')::text))
  AND NOT (c.id = ANY(@exclude::uuid[]))
  AND (NOT @after_set::bool
       OR ((c.name IS NULL), COALESCE(omni_unaccent(lower(c.name)), ''), c.id) > (@after_unnamed::bool, @after_key::text, @after_id::uuid))
ORDER BY (c.name IS NULL), COALESCE(omni_unaccent(lower(c.name)), ''), c.id
LIMIT @lim;

-- name: SearchWroteIn :many
-- Spec 0056: the conversations where the person wrote a message or a note (index messages_by_user_sender).
SELECT DISTINCT conversation_id FROM messages
WHERE tenant_id = @tenant_id AND sender_id = @user_id::uuid AND sender_type = 'user';
