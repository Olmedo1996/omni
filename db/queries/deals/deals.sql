-- Spec 0060: deals and their history. Every query filters by tenant_id even though RLS
-- filters too.

-- name: InsertDeal :exec
INSERT INTO deals (id, tenant_id, pipeline_id, stage_id, title, contact_id, conversation_id, owner_id,
    amount_cents, expected_close_on, notes, status, lost_reason, position, closed_at, created_by, created_at, updated_at)
VALUES (@id, @tenant_id, @pipeline_id, @stage_id, @title, @contact_id, sqlc.narg(conversation_id), sqlc.narg(owner_id),
    @amount_cents, sqlc.narg(expected_close_on), @notes, @status, sqlc.narg(lost_reason), @position,
    sqlc.narg(closed_at), sqlc.narg(created_by), @now, @now);

-- name: GetDeal :one
SELECT d.*, coalesce(c.name, '')::text AS contact_name, coalesce(u.display_name, '')::text AS owner_name
FROM deals d
JOIN contacts c ON c.tenant_id = d.tenant_id AND c.id = d.contact_id
LEFT JOIN users u ON u.id = d.owner_id
WHERE d.tenant_id = @tenant_id AND d.id = @id;

-- name: LockDeal :one
SELECT * FROM deals WHERE tenant_id = @tenant_id AND id = @id FOR UPDATE;

-- name: UpdateDeal :execrows
-- No row: the version moved.
UPDATE deals
SET title = @title, amount_cents = @amount_cents, expected_close_on = sqlc.narg(expected_close_on),
    notes = @notes, owner_id = sqlc.narg(owner_id), version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version;

-- name: MoveDeal :execrows
UPDATE deals
SET stage_id = @stage_id, status = @status, position = @position, lost_reason = sqlc.narg(lost_reason),
    closed_at = sqlc.narg(closed_at), version = version + 1, updated_at = @now
WHERE tenant_id = @tenant_id AND id = @id AND version = @version;

-- name: DeleteDeal :execrows
DELETE FROM deals WHERE tenant_id = @tenant_id AND id = @id AND version = @version;

-- name: DealPosition :one
-- The position of a card of the column, as a neighbour of the card being moved.
SELECT position FROM deals WHERE tenant_id = @tenant_id AND stage_id = @stage_id AND id = @id;

-- name: LastPosition :one
SELECT coalesce(max(position), 0)::double precision FROM deals WHERE tenant_id = @tenant_id AND stage_id = @stage_id;

-- name: NextPosition :one
-- The first card after a position: the neighbour below a card put after another.
SELECT position FROM deals
WHERE tenant_id = @tenant_id AND stage_id = @stage_id AND position > @after AND id <> @moving
ORDER BY position, id LIMIT 1;

-- name: PreviousPosition :one
SELECT position FROM deals
WHERE tenant_id = @tenant_id AND stage_id = @stage_id AND position < @before AND id <> @moving
ORDER BY position DESC, id DESC LIMIT 1;

-- name: RenumberStage :exec
-- The cards of a column spread out again, keeping their order.
UPDATE deals d SET position = r.n * 1024
FROM (SELECT x.id, row_number() OVER (ORDER BY x.position, x.id) AS n FROM deals x
      WHERE x.tenant_id = @tenant_id AND x.stage_id = @stage_id) r
WHERE d.tenant_id = @tenant_id AND d.id = r.id;

-- name: BoardTotals :many
-- Per stage: how many deals and their amount. Closing stages count only what closed since
-- @closed_since.
SELECT d.stage_id, count(*)::bigint AS n, coalesce(sum(d.amount_cents), 0)::bigint AS amount
FROM deals d
LEFT JOIN contacts c ON c.tenant_id = d.tenant_id AND c.id = d.contact_id
WHERE d.tenant_id = @tenant_id AND d.pipeline_id = @pipeline_id
  AND (d.status = 'open' OR d.closed_at >= @closed_since)
  AND (sqlc.narg(owner_id)::uuid IS NULL OR d.owner_id = sqlc.narg(owner_id))
  AND (@q::text = '' OR d.title ILIKE '%' || @q || '%' OR c.name ILIKE '%' || @q || '%')
GROUP BY d.stage_id;

-- name: StageDeals :many
-- A page of the cards of a column, in their order.
SELECT d.*, coalesce(c.name, '')::text AS contact_name, coalesce(u.display_name, '')::text AS owner_name
FROM deals d
JOIN contacts c ON c.tenant_id = d.tenant_id AND c.id = d.contact_id
LEFT JOIN users u ON u.id = d.owner_id
WHERE d.tenant_id = @tenant_id AND d.stage_id = @stage_id
  AND (d.status = 'open' OR d.closed_at >= @closed_since)
  AND (sqlc.narg(owner_id)::uuid IS NULL OR d.owner_id = sqlc.narg(owner_id))
  AND (@q::text = '' OR d.title ILIKE '%' || @q || '%' OR c.name ILIKE '%' || @q || '%')
  AND (d.position, d.id) > (@after_position::double precision, @after_id::uuid)
ORDER BY d.position, d.id
LIMIT @lim;

-- name: ContactDeals :many
-- The deals of a contact, and of the contacts merged into it; open ones first.
SELECT d.*, coalesce(c.name, '')::text AS contact_name, coalesce(u.display_name, '')::text AS owner_name
FROM deals d
JOIN contacts c ON c.tenant_id = d.tenant_id AND c.id = d.contact_id
LEFT JOIN users u ON u.id = d.owner_id
WHERE d.tenant_id = @tenant_id
  AND (d.contact_id = @contact_id OR c.merged_into_id = @contact_id)
ORDER BY d.status <> 'open', d.created_at DESC
LIMIT 100;

-- name: ConversationDeals :many
SELECT d.*, coalesce(c.name, '')::text AS contact_name, coalesce(u.display_name, '')::text AS owner_name
FROM deals d
JOIN contacts c ON c.tenant_id = d.tenant_id AND c.id = d.contact_id
LEFT JOIN users u ON u.id = d.owner_id
WHERE d.tenant_id = @tenant_id AND d.conversation_id = @conversation_id
ORDER BY d.status <> 'open', d.created_at DESC
LIMIT 100;

-- name: InsertDealEvent :exec
INSERT INTO deal_events (id, tenant_id, deal_id, kind, from_stage, to_stage, actor_id, at)
VALUES (@id, @tenant_id, @deal_id, @kind, sqlc.narg(from_stage), sqlc.narg(to_stage), sqlc.narg(actor_id), @at);

-- name: DealEvents :many
SELECT e.*, coalesce(u.display_name, '')::text AS actor_name
FROM deal_events e
LEFT JOIN users u ON u.id = e.actor_id
WHERE e.tenant_id = @tenant_id AND e.deal_id = @deal_id
ORDER BY e.at, e.id;

-- name: ContactExists :one
SELECT EXISTS (SELECT 1 FROM contacts WHERE tenant_id = @tenant_id AND id = @id AND deleted_at IS NULL)::bool;

-- name: ConversationContact :one
-- The contact of a conversation: a deal from a conversation belongs to its contact.
SELECT contact_id FROM conversations WHERE tenant_id = @tenant_id AND id = @id;

-- name: IsMember :one
SELECT EXISTS (SELECT 1 FROM memberships WHERE tenant_id = @tenant_id AND user_id = @user_id)::bool;

-- name: ReportReached :many
-- The funnel of a pipeline (spec 0073): of the deals created since @since, how many reached each
-- open stage, by the furthest open stage each one was in (its own or one it moved to). A won deal
-- reached them all.
WITH created AS (
  SELECT d.id, d.stage_id, d.status FROM deals d
  WHERE d.tenant_id = @tenant_id AND d.pipeline_id = @pipeline_id AND d.created_at >= @since
), visited AS (
  SELECT c.id, c.status, c.stage_id AS stage FROM created c
  UNION ALL
  SELECT c.id, c.status, e.to_stage AS stage FROM created c
  JOIN deal_events e ON e.tenant_id = @tenant_id AND e.deal_id = c.id AND e.to_stage IS NOT NULL
), furthest AS (
  SELECT v.id, v.status, max(s.position) AS pos
  FROM visited v
  LEFT JOIN pipeline_stages s ON s.tenant_id = @tenant_id AND s.id = v.stage AND s.kind = 'open'
  GROUP BY v.id, v.status
)
SELECT st.id AS stage_id,
  (SELECT count(*) FROM furthest f WHERE f.status = 'won' OR f.pos >= st.position)::bigint AS reached
FROM pipeline_stages st
WHERE st.tenant_id = @tenant_id AND st.pipeline_id = @pipeline_id AND st.kind = 'open' AND st.archived_at IS NULL;

-- name: ReportOutcomes :one
-- What was created, won and lost in a pipeline since @since, with the days a won deal took.
SELECT
  count(*) FILTER (WHERE d.created_at >= @since)::bigint AS created,
  count(*) FILTER (WHERE d.status = 'won' AND d.closed_at >= @since)::bigint AS won,
  coalesce(sum(d.amount_cents) FILTER (WHERE d.status = 'won' AND d.closed_at >= @since), 0)::bigint AS won_amount,
  coalesce(avg(extract(epoch FROM d.closed_at - d.created_at) / 86400) FILTER (WHERE d.status = 'won' AND d.closed_at >= @since), 0)::float8 AS won_days,
  count(*) FILTER (WHERE d.status = 'lost' AND d.closed_at >= @since)::bigint AS lost,
  coalesce(sum(d.amount_cents) FILTER (WHERE d.status = 'lost' AND d.closed_at >= @since), 0)::bigint AS lost_amount
FROM deals d
WHERE d.tenant_id = @tenant_id AND d.pipeline_id = @pipeline_id AND (d.created_at >= @since OR d.closed_at >= @since);

-- name: ReportLostReasons :many
-- Why deals were lost since @since, the most common first.
SELECT coalesce(d.lost_reason, '')::text AS reason, count(*)::bigint AS n
FROM deals d
WHERE d.tenant_id = @tenant_id AND d.pipeline_id = @pipeline_id AND d.status = 'lost' AND d.closed_at >= @since
GROUP BY 1 ORDER BY n DESC, reason LIMIT 5;

-- name: ReportOwners :many
-- Per owner: what they won since @since and what they have open now.
SELECT d.owner_id,
  count(*) FILTER (WHERE d.status = 'won' AND d.closed_at >= @since)::bigint AS won,
  coalesce(sum(d.amount_cents) FILTER (WHERE d.status = 'won' AND d.closed_at >= @since), 0)::bigint AS won_amount,
  count(*) FILTER (WHERE d.status = 'open')::bigint AS open,
  coalesce(sum(d.amount_cents) FILTER (WHERE d.status = 'open'), 0)::bigint AS open_amount
FROM deals d
WHERE d.tenant_id = @tenant_id AND d.pipeline_id = @pipeline_id AND (d.status = 'open' OR d.closed_at >= @since)
GROUP BY d.owner_id
ORDER BY won_amount DESC, open_amount DESC
LIMIT 50;
