package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	"github.com/Olmedo1996/omni/internal/platform/listfilter"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// filteredListSQL is ListConversations (db/queries/conversations) with the condition of a filter
// of spec 0038 in place of %s. Its parameters are $1..$19 (the scope of spec 0056 is $17 and
// $18, the tone of spec 0058 $19); the filter's come after.
const filteredListSQL = `SELECT c.* FROM conversations c
WHERE c.tenant_id = $1
  AND c.inbox_id = ANY($2::uuid[])
  AND ($3::text = '' OR c.status = $3::text)
  AND ($4::uuid = '00000000-0000-0000-0000-000000000000' OR c.inbox_id = $4::uuid)
  AND ($5::text = ''
       OR ($5::text = 'unassigned' AND c.assignee_id IS NULL)
       OR ($5::text = 'user' AND c.assignee_id = $6::uuid))
  AND ($7::uuid = '00000000-0000-0000-0000-000000000000' OR c.contact_id = $7::uuid)
  AND ($8::text = ''
       OR ($8::text = 'none' AND c.team_id IS NULL)
       OR ($8::text = 'teams' AND c.team_id = ANY($9::uuid[])))
  AND ($10::boolean = false OR c.id = ANY($11::uuid[]))
  AND ($12::boolean = false OR (c.last_activity_at, c.id) < ($13::timestamptz, $14::uuid))
  AND ($15::boolean = false OR c.assistant_since IS NOT NULL)
  AND ($19::boolean = false OR c.tone = 'negative' OR c.tone_urgent)
  AND ($17::text IN ('', 'all')
       OR ($17::text = 'unassigned_and_own' AND (c.assignee_id IS NULL OR c.assignee_id = $18::uuid))
       OR ($17::text = 'participating' AND (c.assignee_id = $18::uuid OR EXISTS (
            SELECT 1 FROM messages AS sm
            WHERE sm.tenant_id = c.tenant_id AND sm.sender_id = $18::uuid
              AND sm.conversation_id = c.id AND sm.sender_type = 'user'))))
  AND (%s)
ORDER BY c.last_activity_at DESC, c.id DESC
LIMIT $16`

const filteredListParams = 19

// contactAttrs is the jsonb of the values of the contact of the conversation.
const contactAttrs = `(SELECT ct.custom_attributes FROM contacts ct WHERE ct.tenant_id = c.tenant_id AND ct.id = c.contact_id)`

const tagCondition = `EXISTS (SELECT 1 FROM conversation_tags t WHERE t.tenant_id = c.tenant_id AND t.conversation_id = %s AND t.tag = ANY(%s::text[]))`

// filterFields are the fields of a filter of the conversations list (spec 0038 §7).
func filterFields(f *app.AdvancedFilter) listfilter.Fields {
	return func(name string) (listfilter.Spec, bool) {
		switch name {
		case "inbox":
			return listfilter.Spec{Kind: listfilter.KindRef, Column: "c.inbox_id"}, true
		case "assignee":
			return listfilter.Spec{Kind: listfilter.KindRef, Column: "c.assignee_id", Nullable: true}, true
		case "team":
			return listfilter.Spec{Kind: listfilter.KindRef, Column: "c.team_id", Nullable: true}, true
		case "priority":
			return listfilter.Spec{Kind: listfilter.KindEnum, Column: "c.priority", Words: []string{
				string(domain.PriorityNone), string(domain.PriorityLow), string(domain.PriorityMedium),
				string(domain.PriorityHigh), string(domain.PriorityUrgent),
			}}, true
		case "tag":
			return listfilter.Spec{Kind: listfilter.KindTag, Column: "c.id", Tags: tagCondition}, true
		case "sla":
			return listfilter.Spec{Kind: listfilter.KindIDs, Column: "c.id"}, true
		case "created_at":
			return listfilter.Spec{Kind: listfilter.KindTimestamp, Column: "c.created_at"}, true
		case "last_activity_at":
			return listfilter.Spec{Kind: listfilter.KindTimestamp, Column: "c.last_activity_at"}, true
		}
		if key, ok := strings.CutPrefix(name, "contact.attr."); ok {
			return attrSpec(f.ContactAttrs, contactAttrs, key)
		}
		if key, ok := strings.CutPrefix(name, "attr."); ok {
			return attrSpec(f.Attributes, "c.custom_attributes", key)
		}
		return listfilter.Spec{}, false
	}
}

func attrSpec(types map[string]customattrs.Field, column, key string) (listfilter.Spec, bool) {
	t, ok := types[key]
	if !ok {
		// A deleted attribute a saved view still names: its condition is left out (spec 0038 §4).
		return listfilter.Spec{Kind: listfilter.KindIgnored}, true
	}
	return listfilter.Spec{Kind: listfilter.KindAttr, Column: column, Key: key, Attr: t}, true
}

// listFiltered runs the list with the filter of spec 0038, in the transaction of ctx.
func listFiltered(ctx context.Context, p sqlcgen.ListConversationsParams, f *app.AdvancedFilter) ([]domain.Conversation, error) {
	b := listfilter.NewBuilder(filteredListParams + 1)
	cond, err := listfilter.Compile(f.Filter, filterFields(f), b, f.Now)
	if err != nil {
		return nil, err
	}
	if cond == "" {
		cond = "true"
	}
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	args := append([]any{
		p.TenantID, p.InboxIds, p.Status, p.FilterInbox, p.AssigneeFilter, p.AssigneeUser, p.FilterContact,
		p.TeamFilter, p.TeamIds, p.OnlyIdsSet, p.OnlyIds, p.HasCursor, p.CursorAt, p.CursorID, p.AssistantOnly, p.PageSize,
		p.Scope, p.ScopeUser, p.UpsetOnly,
	}, b.Args()...)
	rows, err := t.Query(ctx, fmt.Sprintf(filteredListSQL, cond), args...)
	if err != nil {
		return nil, fmt.Errorf("conversations: filtered list: %w", err)
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sqlcgen.Conversation])
	if err != nil {
		return nil, fmt.Errorf("conversations: filtered list: %w", err)
	}
	out := make([]domain.Conversation, len(list))
	for i, r := range list {
		out[i] = toDomain(r)
	}
	return out, nil
}
