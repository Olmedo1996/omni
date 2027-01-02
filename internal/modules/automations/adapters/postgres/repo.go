// Package postgres implements the automations persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), whose company comes from the context, so row
// level security applies; the list of companies of the retention runs without a company.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/automations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/automations/app"
	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the automations repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return zero, ptenancy.ErrNoTenant
	}
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), tenant)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	case isUnique(err):
		return v, domain.ErrNameTaken
	}
	return v, fmt.Errorf("automations: %s: %w", what, err)
}

func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

func toRule(r sqlcgen.AutomationRule) (domain.Rule, error) {
	out := domain.Rule{
		ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description, Event: domain.Event(r.Event),
		Position: int(r.Position), StopAfterMatch: r.StopAfterMatch, Active: r.Active, Version: r.Version,
		UpdatedBy: r.UpdatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.WaitMinutes.Valid {
		w := int(r.WaitMinutes.Int32)
		out.WaitMinutes = &w
	}
	if err := json.Unmarshal(r.Conditions, &out.Conditions); err != nil {
		return domain.Rule{}, fmt.Errorf("automations: decode conditions: %w", err)
	}
	if err := json.Unmarshal(r.Actions, &out.Actions); err != nil {
		return domain.Rule{}, fmt.Errorf("automations: decode actions: %w", err)
	}
	return out, nil
}

func toRules(rows []sqlcgen.AutomationRule) ([]domain.Rule, error) {
	out := make([]domain.Rule, len(rows))
	for i, r := range rows {
		var err error
		if out[i], err = toRule(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ListRules implements app.Repository.
func (Repo) ListRules(ctx context.Context) ([]domain.Rule, error) {
	rows, err := run(ctx, "list rules", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.AutomationRule, error) {
		return q.ListRules(ctx, t)
	})
	if err != nil {
		return nil, err
	}
	return toRules(rows)
}

// ActiveRules implements app.Repository.
func (Repo) ActiveRules(ctx context.Context, event domain.Event) ([]domain.Rule, error) {
	rows, err := run(ctx, "active rules", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.AutomationRule, error) {
		return q.ActiveRules(ctx, sqlcgen.ActiveRulesParams{TenantID: t, Event: string(event)})
	})
	if err != nil {
		return nil, err
	}
	return toRules(rows)
}

// HasWork implements app.Repository.
func (Repo) HasWork(ctx context.Context, event domain.Event, withReplies bool) (bool, error) {
	b, err := run(ctx, "has work", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (pgtype.Bool, error) {
		return q.HasWork(ctx, sqlcgen.HasWorkParams{TenantID: t, Event: string(event), WithReplies: withReplies})
	})
	return b.Bool, err
}

// GetRule implements app.Repository.
func (Repo) GetRule(ctx context.Context, id uuid.UUID) (domain.Rule, error) {
	row, err := run(ctx, "get rule", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.AutomationRule, error) {
		return q.GetRule(ctx, sqlcgen.GetRuleParams{TenantID: t, ID: id})
	})
	if err != nil {
		return domain.Rule{}, err
	}
	return toRule(row)
}

// CountRules implements app.Repository.
func (Repo) CountRules(ctx context.Context) (int, error) {
	n, err := run(ctx, "count rules", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.CountRules(ctx, t)
	})
	return int(n), err
}

// NextPosition implements app.Repository.
func (Repo) NextPosition(ctx context.Context) (int, error) {
	n, err := run(ctx, "next position", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int32, error) {
		return q.NextPosition(ctx, t)
	})
	return int(n), err
}

// InsertRule implements app.Repository.
func (Repo) InsertRule(ctx context.Context, r domain.Rule) (domain.Rule, error) {
	conds, acts, err := encode(r.Conditions, r.Actions)
	if err != nil {
		return domain.Rule{}, err
	}
	row, err := run(ctx, "insert rule", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.AutomationRule, error) {
		return q.InsertRule(ctx, sqlcgen.InsertRuleParams{
			ID: r.ID, TenantID: t, Name: r.Name, Description: r.Description, Event: string(r.Event), WaitMinutes: waitParam(r.WaitMinutes), Conditions: conds,
			Actions: acts, Position: int32(r.Position), StopAfterMatch: r.StopAfterMatch, Active: r.Active, //nolint:gosec // at most MaxRules
			UserID: r.UpdatedBy, Now: r.CreatedAt,
		})
	})
	if err != nil {
		return domain.Rule{}, err
	}
	return toRule(row)
}

// UpdateRule implements app.Repository.
func (Repo) UpdateRule(ctx context.Context, id uuid.UUID, version int32, f domain.Fields, user uuid.UUID, now time.Time) (domain.Rule, error) {
	conds, acts, err := encode(f.Conditions, f.Actions)
	if err != nil {
		return domain.Rule{}, err
	}
	row, err := run(ctx, "update rule", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.AutomationRule, error) {
		row, err := q.UpdateRule(ctx, sqlcgen.UpdateRuleParams{
			Name: f.Name, Description: f.Description, Event: string(f.Event), WaitMinutes: waitParam(f.WaitMinutes), Conditions: conds, Actions: acts,
			StopAfterMatch: f.StopAfterMatch, UserID: &user, Now: now, TenantID: t, ID: id, Version: version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			// Missing or moved on: tell the two apart.
			if _, gerr := q.GetRule(ctx, sqlcgen.GetRuleParams{TenantID: t, ID: id}); gerr == nil {
				return row, domain.ErrVersionConflict
			}
		}
		return row, err
	})
	if err != nil {
		return domain.Rule{}, err
	}
	return toRule(row)
}

// SetActive implements app.Repository.
func (Repo) SetActive(ctx context.Context, id uuid.UUID, active bool, user uuid.UUID, now time.Time) (domain.Rule, error) {
	row, err := run(ctx, "set active", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.AutomationRule, error) {
		return q.SetRuleActive(ctx, sqlcgen.SetRuleActiveParams{Active: active, UserID: &user, Now: now, TenantID: t, ID: id})
	})
	if err != nil {
		return domain.Rule{}, err
	}
	return toRule(row)
}

// DeleteRule implements app.Repository.
func (Repo) DeleteRule(ctx context.Context, id uuid.UUID) error {
	n, err := run(ctx, "delete rule", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.DeleteRule(ctx, sqlcgen.DeleteRuleParams{TenantID: t, ID: id})
	})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return err
}

// SetPositions implements app.Repository.
func (Repo) SetPositions(ctx context.Context, ids []uuid.UUID, now time.Time) error {
	_, err := run(ctx, "set positions", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (struct{}, error) {
		for i, id := range ids {
			if err := q.SetRulePosition(ctx, sqlcgen.SetRulePositionParams{Position: int32(i), Now: now, TenantID: t, ID: id}); err != nil { //nolint:gosec // at most MaxRules
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}

// LastActed implements app.Repository.
func (Repo) LastActed(ctx context.Context) (map[uuid.UUID]time.Time, error) {
	rows, err := run(ctx, "last acted", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.LastActedRow, error) {
		return q.LastActed(ctx, t)
	})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]time.Time, len(rows))
	for _, r := range rows {
		out[r.RuleID] = r.LastActed
	}
	return out, nil
}

// RunOutcome implements app.Repository.
func (Repo) RunOutcome(ctx context.Context, rule, event uuid.UUID) (string, error) {
	o, err := run(ctx, "run outcome", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (string, error) {
		return q.RunOutcome(ctx, sqlcgen.RunOutcomeParams{TenantID: t, RuleID: rule, EventID: event})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return "", nil
	}
	return o, err
}

// InsertRun implements app.Repository.
func (Repo) InsertRun(ctx context.Context, r app.RunRecord) (bool, error) {
	details, err := json.Marshal(r.Details)
	if err != nil {
		return false, err
	}
	if r.Details == nil {
		details = []byte("[]")
	}
	n, err := run(ctx, "insert run", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.InsertRun(ctx, sqlcgen.InsertRunParams{
			ID: r.ID, TenantID: t, RuleID: r.RuleID, RuleName: r.RuleName, RuleVersion: r.RuleVersion, RuleSnapshot: r.Snapshot,
			EventID: r.EventID, Event: string(r.Event), ConversationID: r.ConversationID, Depth: int16(min(r.Depth, 32767)), //nolint:gosec // bounded
			Outcome: r.Outcome, Details: details, Now: r.CreatedAt,
		})
	})
	return n == 1, err
}

// RunDetails implements app.Repository.
func (Repo) RunDetails(ctx context.Context, id uuid.UUID) ([]domain.ActionResult, error) {
	raw, err := run(ctx, "run details", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]byte, error) {
		return q.GetRunDetailsForUpdate(ctx, sqlcgen.GetRunDetailsForUpdateParams{TenantID: t, ID: id})
	})
	if err != nil {
		return nil, err
	}
	var out []domain.ActionResult
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("automations: run details: %w", err)
	}
	return out, nil
}

// SetRunDetails implements app.Repository.
func (Repo) SetRunDetails(ctx context.Context, id uuid.UUID, details []domain.ActionResult) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return err
	}
	n, err := run(ctx, "set run details", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.SetRunDetails(ctx, sqlcgen.SetRunDetailsParams{TenantID: t, ID: id, Details: raw})
	})
	if err == nil && n == 0 {
		return domain.ErrNotFound
	}
	return err
}

// ActedSince implements app.Repository.
func (Repo) ActedSince(ctx context.Context, rule, conversation uuid.UUID, since time.Time) (int, error) {
	n, err := run(ctx, "acted since", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.ActedSince(ctx, sqlcgen.ActedSinceParams{TenantID: t, RuleID: rule, ConversationID: conversation, Since: since})
	})
	return int(n), err
}

// ListRuns implements app.Repository.
func (Repo) ListRuns(ctx context.Context, rule uuid.UUID, after *app.RunCursor, limit int) ([]app.RunRecord, error) {
	p := sqlcgen.ListRunsParams{RuleID: rule, Max: int32(min(limit, 1000))} //nolint:gosec // bounded
	if after != nil {
		p.AfterAt, p.AfterID = &after.At, &after.ID
	}
	rows, err := run(ctx, "list runs", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.ListRunsRow, error) {
		p.TenantID = t
		return q.ListRuns(ctx, p)
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.RunRecord, len(rows))
	for i, r := range rows {
		out[i] = app.RunRecord{
			ID: r.ID, RuleID: r.RuleID, RuleName: r.RuleName, RuleVersion: r.RuleVersion, Snapshot: r.RuleSnapshot,
			EventID: r.EventID, Event: domain.Event(r.Event), ConversationID: r.ConversationID, Depth: int(r.Depth),
			Outcome: r.Outcome, CreatedAt: r.CreatedAt, ConversationNumber: r.ConversationNumber,
		}
		if err := json.Unmarshal(r.Details, &out[i].Details); err != nil {
			return nil, fmt.Errorf("automations: decode run details: %w", err)
		}
	}
	return out, nil
}

// PurgeRuns implements app.Repository.
func (Repo) PurgeRuns(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "purge runs", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.PurgeRuns(ctx, sqlcgen.PurgeRunsParams{TenantID: t, Before: before})
	})
}

// TenantIDs implements app.Repository; it runs without a company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDsForRunPurge(ctx)
	if err != nil {
		return nil, fmt.Errorf("automations: list companies: %w", err)
	}
	return ids, nil
}

func toAutoReplies(r sqlcgen.InboxAutoReply) (domain.AutoReplies, error) {
	out := domain.AutoReplies{Version: r.Version}
	if r.TimeZone != nil {
		out.TimeZone = *r.TimeZone
	}
	if r.GreetingMessage != nil {
		out.Greeting = *r.GreetingMessage
	}
	if r.OutOfOfficeMessage != nil {
		out.OutOfOffice = *r.OutOfOfficeMessage
	}
	if r.AutoResolveHours.Valid {
		out.AutoResolveHours = int(r.AutoResolveHours.Int16)
	}
	if r.AutoResolveMessage != nil {
		out.AutoResolveMessage = *r.AutoResolveMessage
	}
	out.AutoResolveWaiting = r.AutoResolveWaiting
	if err := json.Unmarshal(r.Hours, &out.Hours); err != nil {
		return domain.AutoReplies{}, fmt.Errorf("automations: decode hours: %w", err)
	}
	return out, nil
}

// AutoReplies implements app.Repository.
func (Repo) AutoReplies(ctx context.Context, inbox uuid.UUID) (domain.AutoReplies, error) {
	row, err := run(ctx, "get auto replies", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.InboxAutoReply, error) {
		return q.GetAutoReplies(ctx, sqlcgen.GetAutoRepliesParams{TenantID: t, InboxID: inbox})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.AutoReplies{}, nil
	}
	if err != nil {
		return domain.AutoReplies{}, err
	}
	return toAutoReplies(row)
}

// SaveAutoReplies implements app.Repository.
func (Repo) SaveAutoReplies(ctx context.Context, inbox uuid.UUID, a domain.AutoReplies, user uuid.UUID, now time.Time) (domain.AutoReplies, error) {
	hours := a.Hours
	if hours == nil {
		hours = domain.Schedule{}
	}
	h, err := json.Marshal(hours)
	if err != nil {
		return domain.AutoReplies{}, err
	}
	tz, greet, ooo, closing := opt(a.TimeZone), opt(a.Greeting), opt(a.OutOfOffice), opt(a.AutoResolveMessage)
	var closeHours pgtype.Int2
	if a.AutoResolveHours > 0 {
		closeHours = pgtype.Int2{Int16: int16(a.AutoResolveHours), Valid: true} //nolint:gosec // at most MaxAutoResolveHours
	}
	row, err := run(ctx, "save auto replies", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.InboxAutoReply, error) {
		if a.Version == 0 {
			row, err := q.InsertAutoReplies(ctx, sqlcgen.InsertAutoRepliesParams{
				TenantID: t, InboxID: inbox, TimeZone: tz, Hours: h, GreetingMessage: greet, OutOfOfficeMessage: ooo,
				AutoResolveHours: closeHours, AutoResolveMessage: closing, AutoResolveWaiting: a.AutoResolveWaiting, UserID: &user, Now: now,
			})
			if errors.Is(err, pgx.ErrNoRows) { // somebody saved first
				return row, domain.ErrVersionConflict
			}
			return row, err
		}
		row, err := q.UpdateAutoReplies(ctx, sqlcgen.UpdateAutoRepliesParams{
			TimeZone: tz, Hours: h, GreetingMessage: greet, OutOfOfficeMessage: ooo,
			AutoResolveHours: closeHours, AutoResolveMessage: closing, AutoResolveWaiting: a.AutoResolveWaiting, UserID: &user, Now: now,
			TenantID: t, InboxID: inbox, Version: a.Version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return row, domain.ErrVersionConflict
		}
		return row, err
	})
	if err != nil {
		return domain.AutoReplies{}, err
	}
	return toAutoReplies(row)
}

// ClaimAutoReply implements app.Repository.
func (Repo) ClaimAutoReply(ctx context.Context, conversation uuid.UUID, kind string, day time.Time) (bool, error) {
	n, err := run(ctx, "claim auto reply", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.ClaimAutoReply(ctx, sqlcgen.ClaimAutoReplyParams{
			TenantID: t, ConversationID: conversation, Kind: kind, Day: pgtype.Date{Time: day, Valid: true},
		})
	})
	return n == 1, err
}

func encode(g domain.Group, a []domain.Action) ([]byte, []byte, error) {
	if g.Conditions == nil {
		g.Conditions = []domain.Condition{}
	}
	conds, err := json.Marshal(g)
	if err != nil {
		return nil, nil, err
	}
	acts, err := json.Marshal(a)
	if err != nil {
		return nil, nil, err
	}
	return conds, acts, nil
}

func opt(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func waitParam(w *int) pgtype.Int4 {
	if w == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: int32(*w), Valid: true} //nolint:gosec // at most MaxWaitMinutes
}

// ArmWait implements app.Repository.
func (Repo) ArmWait(ctx context.Context, w domain.Wait, now time.Time) error {
	_, err := run(ctx, "arm wait", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (struct{}, error) {
		return struct{}{}, q.ArmWait(ctx, sqlcgen.ArmWaitParams{
			ID: w.ID, TenantID: t, RuleID: w.RuleID, ConversationID: w.ConversationID, Kind: string(w.Kind),
			EpisodeSeq: w.EpisodeSeq, DueAt: w.DueAt, Now: now,
		})
	})
	return err
}

// ClaimDueWaits implements app.Repository.
func (Repo) ClaimDueWaits(ctx context.Context, now time.Time, limit int) ([]domain.Wait, error) {
	rows, err := run(ctx, "claim due waits", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.AutomationWait, error) {
		return q.ClaimDueWaits(ctx, sqlcgen.ClaimDueWaitsParams{Now: now, TenantID: t, Max: int32(limit)}) //nolint:gosec // WaitBatch
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Wait, len(rows))
	for i, r := range rows {
		out[i] = domain.Wait{
			ID: r.ID, TenantID: r.TenantID, RuleID: r.RuleID, ConversationID: r.ConversationID, Kind: domain.Event(r.Kind),
			EpisodeSeq: r.EpisodeSeq, DueAt: r.DueAt,
		}
	}
	return out, nil
}

// FinishWait implements app.Repository.
func (Repo) FinishWait(ctx context.Context, id uuid.UUID, status, reason string, now time.Time) error {
	var r *string
	if reason != "" {
		r = &reason
	}
	_, err := run(ctx, "finish wait", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (struct{}, error) {
		return struct{}{}, q.FinishWait(ctx, sqlcgen.FinishWaitParams{Status: status, SkipReason: r, Now: now, TenantID: t, ID: id})
	})
	return err
}

// DiscardRuleWaits implements app.Repository.
func (Repo) DiscardRuleWaits(ctx context.Context, rule uuid.UUID, now time.Time) error {
	_, err := run(ctx, "discard rule waits", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.DiscardRuleWaits(ctx, sqlcgen.DiscardRuleWaitsParams{Now: now, TenantID: t, RuleID: rule})
	})
	return err
}

// PurgeWaits implements app.Repository.
func (Repo) PurgeWaits(ctx context.Context, before time.Time) (int64, error) {
	return run(ctx, "purge waits", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (int64, error) {
		return q.PurgeWaits(ctx, sqlcgen.PurgeWaitsParams{TenantID: t, Before: before})
	})
}

// TenantsWithDueWaits implements app.Repository; it runs without a company. RLS hides the
// waits there, so it lists every company and each one claims its own.
func (Repo) TenantsWithDueWaits(ctx context.Context, _ time.Time) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDsForWaits(ctx)
	if err != nil {
		return nil, fmt.Errorf("automations: list companies with due waits: %w", err)
	}
	return ids, nil
}

// AutoResolveInboxes implements app.Repository (spec 0082).
func (Repo) AutoResolveInboxes(ctx context.Context) ([]app.AutoResolveInbox, error) {
	rows, err := run(ctx, "auto resolve inboxes", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) ([]sqlcgen.AutoResolveInboxesRow, error) {
		return q.AutoResolveInboxes(ctx, t)
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.AutoResolveInbox, 0, len(rows))
	for _, r := range rows {
		in := app.AutoResolveInbox{InboxID: r.InboxID, Hours: int(r.AutoResolveHours.Int16), Waiting: r.AutoResolveWaiting}
		if r.AutoResolveMessage != nil {
			in.Message = *r.AutoResolveMessage
		}
		out = append(out, in)
	}
	return out, nil
}
