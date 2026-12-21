// Package postgres implements the SLA persistence port with sqlc. Every method runs in the
// transaction of the context (tx.From), whose company comes from the context, so row level
// security applies on top of the company each query names.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/sla/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/sla/app"
	"github.com/Olmedo1996/omni/internal/modules/sla/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 5 * time.Second

const uniqueViolation = "23505"

// Repo is the SLA repository.
type Repo struct{}

var _ app.Repository = Repo{}

func q(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return ctx, func() {}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return ctx, cancel, sqlcgen.New(t), nil
}

func wrap(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return fmt.Errorf("sla: %s: %w", what, err)
}

func opt(v int32) *int32 {
	if v == 0 {
		return nil
	}
	return &v
}

func val(v *int32) int32 {
	if v == nil {
		return 0
	}
	return *v
}

func str(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func optStr(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func toPolicy(p sqlcgen.SlaPolicy) domain.Policy {
	return domain.Policy{
		ID: p.ID, Name: p.Name, Description: p.Description, BusinessHours: p.BusinessHours, Version: p.Version,
		ArchivedAt: p.ArchivedAt, CreatedAt: p.CreatedAt,
		Targets: domain.Targets{FirstResponse: val(p.FirstResponseSeconds), NextResponse: val(p.NextResponseSeconds), Resolution: val(p.ResolutionSeconds)},
	}
}

func toApplied(r sqlcgen.ConversationSla) app.Applied {
	return app.Applied{
		ID: r.ID, ConversationID: r.ConversationID, PolicyID: r.PolicyID, PolicyName: r.PolicyName,
		Targets:       domain.Targets{FirstResponse: val(r.FirstResponseSeconds), NextResponse: val(r.NextResponseSeconds), Resolution: val(r.ResolutionSeconds)},
		BusinessHours: r.BusinessHours, InboxID: r.InboxID, StartedAt: r.StartedAt, EndedAt: r.EndedAt, EndReason: str(r.EndReason),
		FirstResponse: domain.Target{Status: domain.Status(str(r.FirstResponseStatus)), DueAt: r.FirstResponseDueAt},
		NextResponse:  domain.Target{Status: domain.Status(str(r.NextResponseStatus)), DueAt: r.NextResponseDueAt},
		Resolution:    domain.Target{Status: domain.Status(str(r.ResolutionStatus)), DueAt: r.ResolutionDueAt},
		Outcome:       str(r.Outcome),
	}
}

// ListPolicies implements app.Repository.
func (Repo) ListPolicies(ctx context.Context, archived bool) ([]domain.Policy, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := db.ListPolicies(ctx, archived)
	if err != nil {
		return nil, wrap("list policies", err)
	}
	out := make([]domain.Policy, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPolicy(r))
	}
	return out, nil
}

// GetPolicy implements app.Repository.
func (Repo) GetPolicy(ctx context.Context, id uuid.UUID) (domain.Policy, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Policy{}, err
	}
	p, err := db.GetPolicy(ctx, id)
	if err != nil {
		return domain.Policy{}, wrap("get policy", err)
	}
	return toPolicy(p), nil
}

func nameTaken(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == uniqueViolation && pg.ConstraintName == "sla_policies_tenant_id_name_key"
}

// InsertPolicy implements app.Repository.
func (Repo) InsertPolicy(ctx context.Context, tenant uuid.UUID, p domain.Policy, by uuid.UUID) (domain.Policy, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Policy{}, err
	}
	r, err := db.InsertPolicy(ctx, sqlcgen.InsertPolicyParams{
		ID: p.ID, TenantID: tenant, Name: p.Name, Description: p.Description, FirstResponseSeconds: opt(p.Targets.FirstResponse),
		NextResponseSeconds: opt(p.Targets.NextResponse), ResolutionSeconds: opt(p.Targets.Resolution),
		BusinessHours: p.BusinessHours, CreatedBy: &by,
	})
	if nameTaken(err) {
		return domain.Policy{}, domain.ErrNameTaken
	}
	if err != nil {
		return domain.Policy{}, wrap("insert policy", err)
	}
	return toPolicy(r), nil
}

// UpdatePolicy implements app.Repository.
func (Repo) UpdatePolicy(ctx context.Context, p domain.Policy) (domain.Policy, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Policy{}, err
	}
	r, err := db.UpdatePolicy(ctx, sqlcgen.UpdatePolicyParams{
		ID: p.ID, Version: p.Version, Name: p.Name, Description: p.Description, FirstResponseSeconds: opt(p.Targets.FirstResponse),
		NextResponseSeconds: opt(p.Targets.NextResponse), ResolutionSeconds: opt(p.Targets.Resolution), BusinessHours: p.BusinessHours,
	})
	switch {
	case nameTaken(err):
		return domain.Policy{}, domain.ErrNameTaken
	case errors.Is(err, pgx.ErrNoRows):
		return domain.Policy{}, domain.ErrVersionConflict
	case err != nil:
		return domain.Policy{}, wrap("update policy", err)
	}
	return toPolicy(r), nil
}

// SetArchived implements app.Repository.
func (Repo) SetArchived(ctx context.Context, id uuid.UUID, at *time.Time) (domain.Policy, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Policy{}, err
	}
	r, err := db.SetPolicyArchived(ctx, sqlcgen.SetPolicyArchivedParams{ID: id, ArchivedAt: at})
	if err != nil {
		return domain.Policy{}, wrap("archive policy", err)
	}
	return toPolicy(r), nil
}

// ConversationState implements app.Repository.
func (Repo) ConversationState(ctx context.Context, id uuid.UUID) (app.ConversationState, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return app.ConversationState{}, err
	}
	r, err := db.ConversationState(ctx, id)
	if err != nil {
		return app.ConversationState{}, wrap("conversation state", err)
	}
	return app.ConversationState{ID: r.ID, InboxID: r.InboxID, TeamID: r.TeamID, AssigneeID: r.AssigneeID, Status: r.Status,
		CycleStartedAt: r.CycleStartedAt, CycleRepliedAt: r.CycleRepliedAt, AwaitingReplySince: r.AwaitingReplySince}, nil
}

// ActiveSLA implements app.Repository.
func (Repo) ActiveSLA(ctx context.Context, conversation uuid.UUID) (app.Applied, bool, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return app.Applied{}, false, err
	}
	r, err := db.ActiveSLA(ctx, conversation)
	if errors.Is(err, pgx.ErrNoRows) {
		return app.Applied{}, false, nil
	}
	if err != nil {
		return app.Applied{}, false, wrap("active sla", err)
	}
	return toApplied(r), true, nil
}

// EndSLA implements app.Repository.
func (Repo) EndSLA(ctx context.Context, id uuid.UUID, reason string, at time.Time) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return wrapErr("end sla", db.EndSLA(ctx, sqlcgen.EndSLAParams{ID: id, EndReason: &reason, EndedAt: &at}))
}

func wrapErr(what string, err error) error {
	if err == nil {
		return nil
	}
	return wrap(what, err)
}

// CloseIntervals implements app.Repository.
func (Repo) CloseIntervals(ctx context.Context, applied uuid.UUID, at time.Time) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := db.CloseWaits(ctx, sqlcgen.CloseWaitsParams{ID: applied, At: &at}); err != nil {
		return wrap("close waits", err)
	}
	return wrapErr("close pauses", db.ClosePauses(ctx, sqlcgen.ClosePausesParams{ID: applied, At: &at}))
}

// InsertSLA implements app.Repository.
func (Repo) InsertSLA(ctx context.Context, tenant uuid.UUID, a app.NewApplied) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return wrapErr("insert sla", db.InsertSLA(ctx, sqlcgen.InsertSLAParams{
		ID: a.ID, TenantID: tenant, ConversationID: a.ConversationID, PolicyID: a.PolicyID, PolicyName: a.PolicyName,
		FirstResponseSeconds: opt(a.Targets.FirstResponse), NextResponseSeconds: opt(a.Targets.NextResponse),
		ResolutionSeconds: opt(a.Targets.Resolution), BusinessHours: a.BusinessHours, InboxID: a.InboxID,
		StartedAt: a.StartedAt, AppliedByType: a.ByType, AppliedByID: a.ByID,
	}))
}

// InsertWait implements app.Repository.
func (Repo) InsertWait(ctx context.Context, tenant, applied uuid.UUID, at time.Time) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return wrapErr("insert wait", db.InsertWait(ctx, sqlcgen.InsertWaitParams{TenantID: tenant, ConversationSlaID: applied, StartedAt: at}))
}

// InsertPause implements app.Repository.
func (Repo) InsertPause(ctx context.Context, tenant, applied uuid.UUID, at time.Time) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	return wrapErr("insert pause", db.InsertPause(ctx, sqlcgen.InsertPauseParams{TenantID: tenant, ConversationSlaID: applied, StartedAt: at}))
}

// Companies implements app.Repository. It runs without a company.
func (Repo) Companies(ctx context.Context) ([]uuid.UUID, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ids, err := db.Companies(ctx)
	if err != nil {
		return nil, wrap("companies", err)
	}
	return ids, nil
}

// TakeToCheck implements app.Repository.
func (Repo) TakeToCheck(ctx context.Context, now time.Time, batch int) ([]app.Applied, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := db.TakeToCheck(ctx, sqlcgen.TakeToCheckParams{Now: &now, Batch: int32(batch)}) //nolint:gosec // a small constant
	if err != nil {
		return nil, wrap("take to check", err)
	}
	out := make([]app.Applied, 0, len(rows))
	for _, r := range rows {
		out = append(out, toApplied(r))
	}
	return out, nil
}

// GetSLA implements app.Repository.
func (Repo) GetSLA(ctx context.Context, id uuid.UUID) (app.Applied, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return app.Applied{}, err
	}
	r, err := db.GetSLA(ctx, id)
	if err != nil {
		return app.Applied{}, wrap("get sla", err)
	}
	return toApplied(r), nil
}

// Intervals implements app.Repository.
func (Repo) Intervals(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]domain.Interval, map[uuid.UUID][]domain.Interval, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, nil, err
	}
	waits, pauses := map[uuid.UUID][]domain.Interval{}, map[uuid.UUID][]domain.Interval{}
	ws, err := db.WaitsOf(ctx, ids)
	if err != nil {
		return nil, nil, wrap("waits", err)
	}
	for _, w := range ws {
		waits[w.ConversationSlaID] = append(waits[w.ConversationSlaID], domain.Interval{From: w.StartedAt, To: w.EndedAt})
	}
	ps, err := db.PausesOf(ctx, ids)
	if err != nil {
		return nil, nil, wrap("pauses", err)
	}
	for _, p := range ps {
		pauses[p.ConversationSlaID] = append(pauses[p.ConversationSlaID], domain.Interval{From: p.StartedAt, To: p.EndedAt})
	}
	return waits, pauses, nil
}

// FactsOf implements app.Repository.
func (Repo) FactsOf(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]app.Facts, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := db.StatesOf(ctx, conversations)
	if err != nil {
		return nil, wrap("facts", err)
	}
	out := make(map[uuid.UUID]app.Facts, len(rows))
	for _, r := range rows {
		out[r.ID] = app.Facts{InboxID: r.InboxID, TeamID: r.TeamID, AssigneeID: r.AssigneeID, CycleRepliedAt: r.CycleRepliedAt}
	}
	return out, nil
}

// SaveEvaluation implements app.Repository.
func (Repo) SaveEvaluation(ctx context.Context, e app.Evaluation) error {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	now := e.Now
	return wrapErr("save evaluation", db.SaveEvaluation(ctx, sqlcgen.SaveEvaluationParams{
		ID:                 e.ID,
		FirstResponseDueAt: e.FirstResponse.DueAt, FirstResponseStatus: optStr(string(e.FirstResponse.Status)),
		NextResponseDueAt: e.NextResponse.DueAt, NextResponseStatus: optStr(string(e.NextResponse.Status)),
		ResolutionDueAt: e.Resolution.DueAt, ResolutionStatus: optStr(string(e.Resolution.Status)),
		Outcome: optStr(e.Outcome), NextCheckAt: e.NextCheck, Now: &now,
	}))
}

// InsertMiss implements app.Repository. false: it was already recorded.
func (Repo) InsertMiss(ctx context.Context, tenant uuid.UUID, m app.MissRow) (bool, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	wait := time.Time{}
	if m.Miss.WaitStartedAt != nil {
		wait = *m.Miss.WaitStartedAt
	}
	_, err = db.InsertMiss(ctx, sqlcgen.InsertMissParams{
		TenantID: tenant, ConversationSlaID: m.AppliedID, Kind: string(m.Miss.Kind), WaitStartedAt: waitKey(wait),
		ConversationID: m.ConversationID, PolicyID: m.PolicyID, InboxID: m.InboxID, TeamID: m.TeamID, AssigneeID: m.AssigneeID,
		DueAt: m.Miss.DueAt, MissedAt: m.Miss.MissedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, wrap("insert miss", err)
	}
	return true, nil
}

// waitKey keys a miss without a wait (first response, resolution) on a fixed early time: the
// column has no NULL so that the primary key holds once per cycle and kind.
func waitKey(t time.Time) time.Time {
	if t.IsZero() {
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return t
}

// CurrentOf implements app.Repository.
func (Repo) CurrentOf(ctx context.Context, conversations []uuid.UUID) (map[uuid.UUID]app.Applied, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := db.CurrentOf(ctx, conversations)
	if err != nil {
		return nil, wrap("current", err)
	}
	out := make(map[uuid.UUID]app.Applied, len(rows))
	for _, r := range rows {
		out[r.ConversationID] = toApplied(r)
	}
	return out, nil
}

// AtRisk implements app.Repository.
func (Repo) AtRisk(ctx context.Context, soon time.Time, limit int) ([]uuid.UUID, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ids, err := db.AtRisk(ctx, sqlcgen.AtRiskParams{Soon: &soon, RowLimit: int32(limit)}) //nolint:gosec // a small constant
	if err != nil {
		return nil, wrap("at risk", err)
	}
	return ids, nil
}

// Breached implements app.Repository.
func (Repo) Breached(ctx context.Context, limit int) ([]uuid.UUID, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ids, err := db.Breached(ctx, int32(limit)) //nolint:gosec // a small constant
	if err != nil {
		return nil, wrap("breached", err)
	}
	return ids, nil
}

// ReportTotals implements app.Repository.
func (Repo) ReportTotals(ctx context.Context, f app.ReportFilter) (app.ReportTotals, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return app.ReportTotals{}, err
	}
	t, err := db.ReportTotals(ctx, sqlcgen.ReportTotalsParams{RangeFrom: f.From, RangeUntil: f.Until, PolicyID: f.Policy,
		InboxID: f.Inbox, TeamID: f.Team, AgentID: f.Agent})
	if err != nil {
		return app.ReportTotals{}, wrap("report totals", err)
	}
	n, err := db.ReportMissCount(ctx, sqlcgen.ReportMissCountParams{RangeFrom: f.From, RangeUntil: f.Until, PolicyID: f.Policy,
		InboxID: f.Inbox, TeamID: f.Team, AgentID: f.Agent})
	if err != nil {
		return app.ReportTotals{}, wrap("report miss count", err)
	}
	return app.ReportTotals{Cycles: t.Cycles, Conversations: t.Conversations, Hit: t.Hit, Missed: t.Missed, Misses: n}, nil
}

// ReportMisses implements app.Repository.
func (Repo) ReportMisses(ctx context.Context, f app.ReportFilter, limit int) ([]app.ReportMiss, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := db.ReportMisses(ctx, sqlcgen.ReportMissesParams{RangeFrom: f.From, RangeUntil: f.Until, PolicyID: f.Policy,
		InboxID: f.Inbox, TeamID: f.Team, AgentID: f.Agent, RowLimit: int32(limit)}) //nolint:gosec // a small constant
	if err != nil {
		return nil, wrap("report misses", err)
	}
	out := make([]app.ReportMiss, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.ReportMiss{Kind: r.Kind, MissedAt: r.MissedAt, DueAt: r.DueAt, ConversationID: r.ConversationID,
			ConversationNumber: r.ConversationNumber, PolicyID: r.PolicyID, PolicyName: r.PolicyName, InboxID: r.InboxID,
			TeamID: r.TeamID, AssigneeID: r.AssigneeID, ContactName: r.ContactName})
	}
	return out, nil
}

// CompanyTimeZone implements app.Repository.
func (Repo) CompanyTimeZone(ctx context.Context, tenant uuid.UUID) (string, error) {
	ctx, cancel, db, err := q(ctx)
	defer cancel()
	if err != nil {
		return "", err
	}
	z, err := db.CompanyTimeZone(ctx, tenant)
	if err != nil {
		return "", wrap("company time zone", err)
	}
	return z, nil
}
