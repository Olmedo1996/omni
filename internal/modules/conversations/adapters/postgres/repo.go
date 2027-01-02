// Package postgres implements the conversations persistence port with sqlc. Every method
// runs in the transaction of the context (tx.From), so row level security applies, and for
// the company of the context.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/customattrs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

const (
	uniqueViolation = "23505"
	activeIndex     = "conversations_one_active"
)

// Repo is the conversations repository. It has no state.
type Repo struct{}

var _ app.Repository = Repo{}

func querier(ctx context.Context) (*sqlcgen.Queries, uuid.UUID, context.Context, context.CancelFunc, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, uuid.Nil, ctx, func() {}, ptenancy.ErrNoTenant
	}
	t, err := tx.From(ctx)
	if err != nil {
		return nil, uuid.Nil, ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return sqlcgen.New(t), tenant, ctx, cancel, nil
}

func toDomain(c sqlcgen.Conversation) domain.Conversation {
	return domain.Conversation{
		ID: c.ID, TenantID: c.TenantID, InboxID: c.InboxID, ContactID: c.ContactID, Number: c.Number,
		Status: domain.Status(c.Status), AssigneeID: c.AssigneeID, AssignedAt: c.AssignedAt, LastSeq: c.LastSeq, LastIncomingSeq: c.LastIncomingSeq, Version: c.Version,
		LastActivityAt: c.LastActivityAt, ResolvedAt: c.ResolvedAt, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		Priority: domain.Priority(c.Priority), LastMessagePreview: c.LastMessagePreview,
		LastMessageDirection: deref(c.LastMessageDirection), FirstReplyAt: c.FirstReplyAt,
		TeamID: c.TeamID, WaitingSince: c.WaitingSince, WaitingReason: deref(c.WaitingReason),
		SnoozedUntil: c.SnoozedUntil, CustomAttributes: attrs(c.CustomAttributes), AwaitingReplySince: c.AwaitingReplySince,
		AssistantSince: c.AssistantSince, AssistantReplies: int(c.AssistantReplies), AssistantSeq: c.AssistantSeq,
		FlowRunID: c.FlowRunID, FlowName: deref(c.FlowName), FlowSince: c.FlowSince,
		Tone: c.Tone, ToneUrgent: c.ToneUrgent, ToneReason: deref(c.ToneReason), ToneSeq: c.ToneSeq, ToneAt: c.ToneAt,
		ToneRaisedTo: domain.Priority(deref(c.ToneRaisedTo)),
	}
}

// attrs decodes the stored values. The column is a JSON object by a CHECK, so a failure means
// a broken row: it reads as no values rather than hiding the conversation.
func attrs(raw []byte) map[string]any {
	v, err := customattrs.Decode(raw)
	if err != nil {
		return map[string]any{}
	}
	return v
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func notFound(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return fmt.Errorf("conversations: %s: %w", what, err)
}

// NextNumber implements app.Repository.
func (Repo) NextNumber(ctx context.Context) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.NextNumber(ctx, tenant)
	if err != nil {
		return 0, fmt.Errorf("conversations: next number: %w", err)
	}
	return n, nil
}

// LockPair implements app.Repository.
func (Repo) LockPair(ctx context.Context, inbox, contact uuid.UUID) error {
	q, _, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.LockPair(ctx, sqlcgen.LockPairParams{InboxID: inbox.String(), ContactID: contact.String()}); err != nil {
		return fmt.Errorf("conversations: lock pair: %w", err)
	}
	return nil
}

// Insert implements app.Repository. The unique index of active conversations is the last
// word: losing it is domain.ErrActiveExists.
func (Repo) Insert(ctx context.Context, c domain.Conversation) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.InsertConversation(ctx, sqlcgen.InsertConversationParams{
		ID: c.ID, TenantID: tenant, Number: c.Number, InboxID: c.InboxID, ContactID: c.ContactID, Now: c.CreatedAt,
	})
	if err != nil {
		return domain.Conversation{}, translate("insert", err)
	}
	return toDomain(row), nil
}

func translate(what string, err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == uniqueViolation && pg.ConstraintName == activeIndex {
		return domain.ErrActiveExists
	}
	return fmt.Errorf("conversations: %s: %w", what, err)
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, id uuid.UUID) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.GetConversation(ctx, sqlcgen.GetConversationParams{TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "get")
	}
	return toDomain(row), nil
}

// ByIDs implements app.Repository.
func (Repo) ByIDs(ctx context.Context, ids []uuid.UUID) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListConversationsByIDs(ctx, sqlcgen.ListConversationsByIDsParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: list by ids: %w", err)
	}
	out := make([]domain.Conversation, len(rows))
	for i, r := range rows {
		out[i] = toDomain(r)
	}
	return out, nil
}

// Lock implements app.Repository.
func (Repo) Lock(ctx context.Context, id uuid.UUID) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.LockConversation(ctx, sqlcgen.LockConversationParams{TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "lock")
	}
	return toDomain(row), nil
}

// ActiveForPair implements app.Repository.
func (Repo) ActiveForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.ActiveForPair(ctx, sqlcgen.ActiveForPairParams{TenantID: tenant, InboxID: inbox, ContactID: contact})
	if err != nil {
		return domain.Conversation{}, notFound(err, "active for pair")
	}
	return toDomain(row), nil
}

// LastResolvedForPair implements app.Repository.
func (Repo) LastResolvedForPair(ctx context.Context, inbox, contact uuid.UUID) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.LastResolvedForPair(ctx, sqlcgen.LastResolvedForPairParams{TenantID: tenant, InboxID: inbox, ContactID: contact})
	if err != nil {
		return domain.Conversation{}, notFound(err, "last resolved")
	}
	return toDomain(row), nil
}

// SetStatus implements app.Repository.
func (Repo) SetStatus(ctx context.Context, id uuid.UUID, status domain.Status, expectedVersion int32, touch bool, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.SetStatus(ctx, sqlcgen.SetStatusParams{
		Status: string(status), Now: now, Touch: touch, TenantID: tenant, ID: id, ExpectedVersion: expectedVersion,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Conversation{}, domain.ErrVersionConflict
	case err != nil:
		return domain.Conversation{}, translate("set status", err)
	}
	return toDomain(row), nil
}

// Touch implements app.Repository.
func (Repo) Touch(ctx context.Context, id uuid.UUID, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.Touch(ctx, sqlcgen.TouchParams{Now: now, TenantID: tenant, ID: id}); err != nil {
		return fmt.Errorf("conversations: touch: %w", err)
	}
	return nil
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, inboxes []uuid.UUID, f app.ListFilter, after *app.Cursor, limit int) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	p := sqlcgen.ListConversationsParams{
		TenantID: tenant, InboxIds: inboxes, Status: string(f.Status),
		FilterInbox: f.InboxID, FilterContact: f.ContactID, AssistantOnly: f.Assistant, UpsetOnly: f.Upset,
		PageSize: int32(limit), //nolint:gosec // limit is bounded by app.MaxPage
		Scope:    string(f.Scope), ScopeUser: f.ScopeUser,
	}
	switch {
	case f.Unassigned:
		p.AssigneeFilter = "unassigned"
	case f.Assignee != uuid.Nil:
		p.AssigneeFilter, p.AssigneeUser = "user", f.Assignee
	}
	if p.InboxIds == nil {
		p.InboxIds = []uuid.UUID{}
	}
	p.TeamIds = []uuid.UUID{}
	switch {
	case f.NoTeam:
		p.TeamFilter = "none"
	case f.Teams != nil:
		p.TeamFilter, p.TeamIds = "teams", f.Teams
	}
	if f.OnlyIDs != nil {
		p.OnlyIdsSet, p.OnlyIds = true, f.OnlyIDs
	}
	if after != nil {
		p.HasCursor, p.CursorAt, p.CursorID = true, after.At, after.ID
	}
	if f.Advanced != nil {
		return listFiltered(ctx, p, f.Advanced)
	}
	rows, err := q.ListConversations(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("conversations: list: %w", err)
	}
	out := make([]domain.Conversation, len(rows))
	for i, r := range rows {
		out[i] = toDomain(r)
	}
	return out, nil
}

// Count implements app.Repository.
func (Repo) Count(ctx context.Context, inboxes []uuid.UUID, user uuid.UUID, scope app.Scope) (app.Counts, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.Counts{}, err
	}
	defer cancel()
	if inboxes == nil {
		inboxes = []uuid.UUID{}
	}
	r, err := q.CountConversations(ctx, sqlcgen.CountConversationsParams{
		TenantID: tenant, UserID: user, InboxIds: inboxes, Scope: string(scope), ScopeUser: user,
	})
	if err != nil {
		return app.Counts{}, fmt.Errorf("conversations: count: %w", err)
	}
	return app.Counts{Mine: r.Mine, Unassigned: r.Unassigned, Open: r.Open, Resolved: r.Resolved}, nil
}

// CountByInbox implements app.Repository (spec 0065).
func (Repo) CountByInbox(ctx context.Context, contact uuid.UUID, inboxes []uuid.UUID, user uuid.UUID, scope app.Scope) (map[uuid.UUID]int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	if inboxes == nil {
		inboxes = []uuid.UUID{}
	}
	rows, err := q.CountContactConversationsByInbox(ctx, sqlcgen.CountContactConversationsByInboxParams{
		TenantID: tenant, ContactID: contact, InboxIds: inboxes, Scope: string(scope), ScopeUser: user,
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: count by inbox: %w", err)
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		out[r.InboxID] = r.Total
	}
	return out, nil
}

// WroteIn implements app.Repository.
func (Repo) WroteIn(ctx context.Context, conversation, user uuid.UUID) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	wrote, err := q.WroteIn(ctx, sqlcgen.WroteInParams{TenantID: tenant, UserID: user, ConversationID: conversation})
	if err != nil {
		return false, fmt.Errorf("conversations: wrote in: %w", err)
	}
	return wrote, nil
}

// InsertEvent implements app.Repository.
func (Repo) InsertEvent(ctx context.Context, e domain.Event) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.InsertEvent(ctx, sqlcgen.InsertEventParams{
		ID: e.ID, TenantID: tenant, ConversationID: e.ConversationID, Kind: e.Kind, ActorType: e.ActorType, ActorID: e.ActorID, TargetID: e.TargetID, Now: e.CreatedAt,
		Reason: optString(e.Reason), ActiveCount: optInt4(e.ActiveCount), ActorLabel: e.ActorLabel, Fields: e.Fields,
	}); err != nil {
		return fmt.Errorf("conversations: insert event: %w", err)
	}
	return nil
}

// ListEvents implements app.Repository.
func (Repo) ListEvents(ctx context.Context, conversation uuid.UUID) ([]domain.Event, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListEvents(ctx, sqlcgen.ListEventsParams{TenantID: tenant, ConversationID: conversation})
	if err != nil {
		return nil, fmt.Errorf("conversations: list events: %w", err)
	}
	out := make([]domain.Event, len(rows))
	for i, r := range rows {
		out[i] = domain.Event{ID: r.ID, ConversationID: r.ConversationID, Kind: r.Kind, ActorType: r.ActorType, ActorID: r.ActorID, TargetID: r.TargetID, CreatedAt: r.CreatedAt, Reason: deref(r.Reason), ActorLabel: r.ActorLabel, Fields: r.Fields}
		if r.ActiveCount.Valid {
			n := int(r.ActiveCount.Int32)
			out[i].ActiveCount = &n
		}
	}
	return out, nil
}

// MarkRead implements app.Repository.
func (Repo) MarkRead(ctx context.Context, conversation, user uuid.UUID, seq int64, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkRead(ctx, sqlcgen.MarkReadParams{TenantID: tenant, ConversationID: conversation, UserID: user, Seq: seq, Now: now}); err != nil {
		return fmt.Errorf("conversations: mark read: %w", err)
	}
	return nil
}

// UnreadCounts implements app.Repository.
func (Repo) UnreadCounts(ctx context.Context, user uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]int, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.UnreadCounts(ctx, sqlcgen.UnreadCountsParams{TenantID: tenant, UserID: user, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: unread counts: %w", err)
	}
	out := make(map[uuid.UUID]int, len(rows))
	for _, r := range rows {
		out[r.ConversationID] = int(r.Unread)
	}
	return out, nil
}

// SetAssignee implements app.Repository. The nil uuid puts the conversation back in the queue.
func (Repo) SetAssignee(ctx context.Context, id, assignee uuid.UUID, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.SetAssignee(ctx, sqlcgen.SetAssigneeParams{AssigneeID: assignee, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "set assignee")
	}
	return toDomain(row), nil
}

// SetTeam implements app.Repository.
func (Repo) SetTeam(ctx context.Context, id, team uuid.UUID, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.SetTeam(ctx, sqlcgen.SetTeamParams{TeamID: team, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "set team")
	}
	return toDomain(row), nil
}

// SetPriority implements app.Repository.
func (Repo) SetPriority(ctx context.Context, id uuid.UUID, p domain.Priority, expectedVersion int32, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.SetPriority(ctx, sqlcgen.SetPriorityParams{
		Priority: string(p), Now: now, TenantID: tenant, ID: id, ExpectedVersion: expectedVersion,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Conversation{}, domain.ErrVersionConflict
	case err != nil:
		return domain.Conversation{}, fmt.Errorf("conversations: set priority: %w", err)
	}
	return toDomain(row), nil
}

// SetTone implements app.Repository.
func (Repo) SetTone(ctx context.Context, id uuid.UUID, tone string, urgent bool, reason string, seq int64, now time.Time) (domain.Conversation, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, false, err
	}
	defer cancel()
	row, err := q.SetTone(ctx, sqlcgen.SetToneParams{
		Tone: tone, Urgent: urgent, Reason: optString(reason), Seq: seq, Now: &now, TenantID: tenant, ID: id,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Conversation{}, false, nil
	case err != nil:
		return domain.Conversation{}, false, fmt.Errorf("conversations: set tone: %w", err)
	}
	return toDomain(row), true, nil
}

// RaiseTonePriority implements app.Repository.
func (Repo) RaiseTonePriority(ctx context.Context, id uuid.UUID, from, to domain.Priority, version int32, now time.Time) (domain.Conversation, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, false, err
	}
	defer cancel()
	p := string(to)
	row, err := q.RaiseTonePriority(ctx, sqlcgen.RaiseTonePriorityParams{
		Priority: p, Now: now, TenantID: tenant, ID: id, FromPriority: string(from), ExpectedVersion: version,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Conversation{}, false, nil
	case err != nil:
		return domain.Conversation{}, false, fmt.Errorf("conversations: raise tone priority: %w", err)
	}
	return toDomain(row), true, nil
}

// SetLastMessage implements app.Repository.
func (Repo) SetLastMessage(ctx context.Context, id uuid.UUID, preview, direction string, isReply bool, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.SetLastMessage(ctx, sqlcgen.SetLastMessageParams{
		Preview: preview, Direction: &direction, IsReply: isReply, Now: now, TenantID: tenant, ID: id,
	}); err != nil {
		return fmt.Errorf("conversations: set last message: %w", err)
	}
	return nil
}

// TagsFor implements app.Repository.
func (Repo) TagsFor(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]string, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListTagsFor(ctx, sqlcgen.ListTagsForParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: list tags: %w", err)
	}
	out := make(map[uuid.UUID][]string, len(ids))
	for _, r := range rows {
		out[r.ConversationID] = append(out[r.ConversationID], r.Tag)
	}
	return out, nil
}

// EmailSubjects implements app.Repository.
func (Repo) EmailSubjects(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.EmailSubjects(ctx, sqlcgen.EmailSubjectsParams{TenantID: tenant, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("conversations: email subjects: %w", err)
	}
	out := make(map[uuid.UUID]string, len(rows))
	for _, r := range rows {
		out[r.ConversationID] = r.Subject
	}
	return out, nil
}

// ReplaceTags implements app.Repository: the tags become exactly the given set.
func (Repo) ReplaceTags(ctx context.Context, id uuid.UUID, tags []string) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if tags == nil {
		tags = []string{}
	}
	if err := q.DeleteTagsNotIn(ctx, sqlcgen.DeleteTagsNotInParams{TenantID: tenant, ConversationID: id, Keep: tags}); err != nil {
		return fmt.Errorf("conversations: delete tags: %w", err)
	}
	if len(tags) == 0 {
		return nil
	}
	if err := q.InsertTags(ctx, sqlcgen.InsertTagsParams{TenantID: tenant, ConversationID: id, Tags: tags}); err != nil {
		return fmt.Errorf("conversations: insert tags: %w", err)
	}
	return nil
}

// TagSuggestions implements app.Repository.
func (Repo) TagSuggestions(ctx context.Context, inboxes []uuid.UUID) ([]app.TagUse, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.TagSuggestions(ctx, sqlcgen.TagSuggestionsParams{TenantID: tenant, InboxIds: inboxes})
	if err != nil {
		return nil, fmt.Errorf("conversations: tag suggestions: %w", err)
	}
	out := make([]app.TagUse, len(rows))
	for i, r := range rows {
		out[i] = app.TagUse{Tag: r.Tag, Uses: r.Uses}
	}
	return out, nil
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optInt4(n *int) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*n), Valid: true} //nolint:gosec // counts of conversations of one person
}

// Snooze implements app.Repository.
func (Repo) Snooze(ctx context.Context, id uuid.UUID, until *time.Time, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.Snooze(ctx, sqlcgen.SnoozeParams{TenantID: tenant, ID: id, Until: until, Now: now})
	if err != nil {
		return domain.Conversation{}, notFound(err, "snooze")
	}
	return toDomain(row), nil
}

// DueSnoozed implements app.Repository.
func (Repo) DueSnoozed(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.DueSnoozed(ctx, sqlcgen.DueSnoozedParams{TenantID: tenant, Now: &now, Max: int32(min(limit, 1000))}) //nolint:gosec // bounded above
	if err != nil {
		return nil, fmt.Errorf("conversations: due snoozed: %w", err)
	}
	return ids, nil
}

// TenantsToWake implements app.Repository. It runs without a company and lists every
// company: row level security would hide their conversations here.
func (Repo) TenantsToWake(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).TenantsToWake(ctx)
	if err != nil {
		return nil, fmt.Errorf("conversations: companies to wake: %w", err)
	}
	return ids, nil
}

// CountForContact implements app.Repository.
func (Repo) CountForContact(ctx context.Context, contact uuid.UUID) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountForContact(ctx, sqlcgen.CountForContactParams{TenantID: tenant, ContactID: contact})
	if err != nil {
		return 0, fmt.Errorf("conversations: count for contact: %w", err)
	}
	return n, nil
}

// RecentIDs implements app.Repository.
func (Repo) RecentIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.RecentConversationIDs(ctx, sqlcgen.RecentConversationIDsParams{TenantID: tenant, Max: int32(min(limit, 500))}) //nolint:gosec // bounded above
	if err != nil {
		return nil, fmt.Errorf("conversations: recent: %w", err)
	}
	return ids, nil
}

// CompanyTags implements app.Repository.
func (Repo) CompanyTags(ctx context.Context, limit int) ([]string, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	tags, err := q.CompanyTags(ctx, sqlcgen.CompanyTagsParams{TenantID: tenant, Max: int32(min(limit, 200))}) //nolint:gosec // bounded above
	if err != nil {
		return nil, fmt.Errorf("conversations: company tags: %w", err)
	}
	return tags, nil
}

// SetAttributes implements app.Repository.
func (Repo) SetAttributes(ctx context.Context, id uuid.UUID, set []byte, unset []string, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	if unset == nil {
		unset = []string{}
	}
	c, err := q.SetConversationAttributes(ctx, sqlcgen.SetConversationAttributesParams{Set: set, Unset: unset, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "set attributes")
	}
	return toDomain(c), nil
}

// CountAttribute implements app.Repository.
func (Repo) CountAttribute(ctx context.Context, key string) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountConversationAttribute(ctx, sqlcgen.CountConversationAttributeParams{TenantID: tenant, Path: customattrs.Path(key)})
	if err != nil {
		return 0, fmt.Errorf("conversations: count attribute: %w", err)
	}
	return n, nil
}

// CountAttributeOptions implements app.Repository.
func (Repo) CountAttributeOptions(ctx context.Context, key string, options []string) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountConversationAttributeOptions(ctx, sqlcgen.CountConversationAttributeOptionsParams{TenantID: tenant, Key: key, Options: options})
	if err != nil {
		return 0, fmt.Errorf("conversations: count attribute options: %w", err)
	}
	return n, nil
}

// PurgeAttribute implements app.Repository.
func (Repo) PurgeAttribute(ctx context.Context, key string, limit int) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.PurgeConversationAttribute(ctx, sqlcgen.PurgeConversationAttributeParams{
		Key: key, TenantID: tenant, Path: customattrs.Path(key), Lim: int32(limit), //nolint:gosec // bounded by the caller
	})
	if err != nil {
		return 0, fmt.Errorf("conversations: purge attribute: %w", err)
	}
	return n, nil
}

// AutoResolveDue implements app.Repository (spec 0082).
func (Repo) AutoResolveDue(ctx context.Context, inbox uuid.UUID, before time.Time, waiting bool, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.AutoResolveDue(ctx, sqlcgen.AutoResolveDueParams{
		TenantID: tenant, InboxID: inbox, Before: before, Waiting: waiting, Max: int32(min(limit, 500)), //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: auto resolve due: %w", err)
	}
	return ids, nil
}
