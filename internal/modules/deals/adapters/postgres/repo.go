// Package postgres implements the persistence of the sales pipeline with sqlc. Every method
// runs in the transaction of the context (tx.From), whose company comes from the context, so
// row level security applies on top of the company each query names.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/deals/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/deals/app"
	"github.com/Olmedo1996/omni/internal/modules/deals/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 10 * time.Second

// Repo is the repository of the module.
type Repo struct{}

var _ app.Repository = Repo{}

func prep(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return ctx, func() {}, nil, uuid.Nil, err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ctx, func() {}, nil, uuid.Nil, ptenancy.ErrNoTenant
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return ctx, cancel, sqlcgen.New(t), tenant, nil
}

func wrap(what string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	return fmt.Errorf("deals: %s: %w", what, err)
}

func toPipeline(p sqlcgen.Pipeline) domain.Pipeline {
	return domain.Pipeline{ID: p.ID, Name: p.Name, Currency: p.Currency, IsDefault: p.IsDefault, Position: int(p.Position),
		Archived: p.ArchivedAt != nil, Version: int(p.Version), CreatedAt: p.CreatedAt}
}

func toStage(s sqlcgen.PipelineStage) domain.Stage {
	return domain.Stage{ID: s.ID, PipelineID: s.PipelineID, Name: s.Name, Kind: domain.Kind(s.Kind),
		Probability: int(s.Probability), Position: int(s.Position)}
}

func toDeal(r sqlcgen.GetDealRow) domain.Deal {
	return domain.Deal{ID: r.ID, PipelineID: r.PipelineID, StageID: r.StageID, Title: r.Title, ContactID: r.ContactID,
		ContactName: r.ContactName, ConversationID: r.ConversationID, OwnerID: r.OwnerID, OwnerName: r.OwnerName,
		AmountCents: r.AmountCents, ExpectedCloseOn: r.ExpectedCloseOn, Notes: r.Notes, Status: domain.Kind(r.Status),
		LostReason: r.LostReason, Position: r.Position, ClosedAt: r.ClosedAt, Version: int(r.Version), CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func plainDeal(d sqlcgen.Deal) domain.Deal {
	return toDeal(sqlcgen.GetDealRow{ID: d.ID, TenantID: d.TenantID, PipelineID: d.PipelineID, StageID: d.StageID, Title: d.Title,
		ContactID: d.ContactID, ConversationID: d.ConversationID, OwnerID: d.OwnerID, AmountCents: d.AmountCents,
		ExpectedCloseOn: d.ExpectedCloseOn, Notes: d.Notes, Status: d.Status, LostReason: d.LostReason, Position: d.Position,
		ClosedAt: d.ClosedAt, Version: d.Version, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt})
}

// CountPipelines implements app.Repository.
func (Repo) CountPipelines(ctx context.Context) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.CountPipelines(ctx, t)
	if err != nil {
		return 0, wrap("count pipelines", err)
	}
	return n, nil
}

// InsertPipeline implements app.Repository.
func (Repo) InsertPipeline(ctx context.Context, p domain.Pipeline, now time.Time) (domain.Pipeline, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Pipeline{}, err
	}
	row, err := qs.InsertPipeline(ctx, sqlcgen.InsertPipelineParams{ID: p.ID, TenantID: t, Name: p.Name, Currency: p.Currency,
		IsDefault: p.IsDefault, Position: int32(p.Position), Now: now}) //nolint:gosec // a handful of pipelines
	if err != nil {
		return domain.Pipeline{}, wrap("insert pipeline", err)
	}
	return toPipeline(row), nil
}

// InsertDefaultPipeline implements app.Repository.
func (Repo) InsertDefaultPipeline(ctx context.Context, p domain.Pipeline, now time.Time) (domain.Pipeline, bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Pipeline{}, false, err
	}
	row, err := qs.InsertDefaultPipeline(ctx, sqlcgen.InsertDefaultPipelineParams{ID: p.ID, TenantID: t, Name: p.Name, Currency: p.Currency, Now: now})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Pipeline{}, false, nil
	}
	if err != nil {
		return domain.Pipeline{}, false, wrap("insert default pipeline", err)
	}
	return toPipeline(row), true, nil
}

// withStages fills the stages of the pipelines in one query.
func withStages(ctx context.Context, qs *sqlcgen.Queries, t uuid.UUID, list []domain.Pipeline) ([]domain.Pipeline, error) {
	if len(list) == 0 {
		return list, nil
	}
	ids := make([]uuid.UUID, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	rows, err := qs.ListStages(ctx, sqlcgen.ListStagesParams{TenantID: t, PipelineIds: ids})
	if err != nil {
		return nil, wrap("list stages", err)
	}
	by := map[uuid.UUID][]domain.Stage{}
	for _, r := range rows {
		by[r.PipelineID] = append(by[r.PipelineID], toStage(r))
	}
	for i := range list {
		list[i].Stages = by[list[i].ID]
	}
	return list, nil
}

// Pipelines implements app.Repository.
func (Repo) Pipelines(ctx context.Context, withArchived bool) ([]domain.Pipeline, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ListPipelines(ctx, sqlcgen.ListPipelinesParams{TenantID: t, WithArchived: withArchived})
	if err != nil {
		return nil, wrap("list pipelines", err)
	}
	out := make([]domain.Pipeline, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPipeline(r))
	}
	return withStages(ctx, qs, t, out)
}

// Pipeline implements app.Repository.
func (Repo) Pipeline(ctx context.Context, id uuid.UUID, lock bool) (domain.Pipeline, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Pipeline{}, err
	}
	var row sqlcgen.Pipeline
	if lock {
		row, err = qs.LockPipeline(ctx, sqlcgen.LockPipelineParams{TenantID: t, ID: id})
	} else {
		row, err = qs.GetPipeline(ctx, sqlcgen.GetPipelineParams{TenantID: t, ID: id})
	}
	if err != nil {
		return domain.Pipeline{}, wrap("get pipeline", err)
	}
	out, err := withStages(ctx, qs, t, []domain.Pipeline{toPipeline(row)})
	if err != nil {
		return domain.Pipeline{}, err
	}
	return out[0], nil
}

// UpdatePipeline implements app.Repository.
func (r Repo) UpdatePipeline(ctx context.Context, p domain.Pipeline, archivedAt *time.Time, version int, now time.Time) (domain.Pipeline, error) {
	c, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Pipeline{}, err
	}
	_, err = qs.UpdatePipeline(c, sqlcgen.UpdatePipelineParams{Name: p.Name, Currency: p.Currency, ArchivedAt: archivedAt, Now: now,
		TenantID: t, ID: p.ID, Version: int32(version)}) //nolint:gosec // versions stay small
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Pipeline{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Pipeline{}, wrap("update pipeline", err)
	}
	return r.Pipeline(ctx, p.ID, false)
}

// TouchPipeline implements app.Repository.
func (Repo) TouchPipeline(ctx context.Context, id uuid.UUID, version int, now time.Time) (domain.Pipeline, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Pipeline{}, err
	}
	row, err := qs.TouchPipeline(ctx, sqlcgen.TouchPipelineParams{Now: now, TenantID: t, ID: id, Version: int32(version)}) //nolint:gosec // versions stay small
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Pipeline{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Pipeline{}, wrap("touch pipeline", err)
	}
	return toPipeline(row), nil
}

// InsertStage implements app.Repository.
func (Repo) InsertStage(ctx context.Context, s domain.Stage, now time.Time) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	err = qs.InsertStage(ctx, sqlcgen.InsertStageParams{ID: s.ID, TenantID: t, PipelineID: s.PipelineID, Name: s.Name, Kind: string(s.Kind),
		Probability: int32(s.Probability), Position: int32(s.Position), Now: now}) //nolint:gosec // bounded by the rules (0-100, 20 stages)
	if err != nil {
		return wrap("insert stage", err)
	}
	return nil
}

// UpdateStage implements app.Repository.
func (Repo) UpdateStage(ctx context.Context, s domain.Stage, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	// Probability is 0 to 100 and position below 20: both fit (spec 0060 §5).
	n, err := qs.UpdateStage(ctx, sqlcgen.UpdateStageParams{Name: s.Name, Kind: string(s.Kind),
		Probability: int32(s.Probability), //nolint:gosec // 0 to 100
		Position:    int32(s.Position),    //nolint:gosec // below MaxStages
		Now:         now, TenantID: t, PipelineID: s.PipelineID, ID: s.ID})
	if err != nil {
		return false, wrap("update stage", err)
	}
	return n == 1, nil
}

// ArchiveStage implements app.Repository.
func (Repo) ArchiveStage(ctx context.Context, id uuid.UUID, now time.Time) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := qs.ArchiveStage(ctx, sqlcgen.ArchiveStageParams{Now: &now, TenantID: t, ID: id}); err != nil {
		return wrap("archive stage", err)
	}
	return nil
}

// DealsInStage implements app.Repository.
func (Repo) DealsInStage(ctx context.Context, stage uuid.UUID) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.DealsInStage(ctx, sqlcgen.DealsInStageParams{TenantID: t, StageID: stage})
	if err != nil {
		return 0, wrap("deals in stage", err)
	}
	return n, nil
}

// Stage implements app.Repository.
func (Repo) Stage(ctx context.Context, id uuid.UUID, lock bool) (domain.Stage, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Stage{}, err
	}
	var row sqlcgen.PipelineStage
	if lock {
		row, err = qs.LockStage(ctx, sqlcgen.LockStageParams{TenantID: t, ID: id})
	} else {
		row, err = qs.GetStage(ctx, sqlcgen.GetStageParams{TenantID: t, ID: id})
	}
	if err != nil {
		return domain.Stage{}, wrap("get stage", err)
	}
	if row.ArchivedAt != nil {
		return domain.Stage{}, domain.ErrNotFound
	}
	return toStage(row), nil
}

// InsertDeal implements app.Repository.
func (Repo) InsertDeal(ctx context.Context, d domain.Deal, now time.Time) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	err = qs.InsertDeal(ctx, sqlcgen.InsertDealParams{ID: d.ID, TenantID: t, PipelineID: d.PipelineID, StageID: d.StageID, Title: d.Title,
		ContactID: d.ContactID, ConversationID: d.ConversationID, OwnerID: d.OwnerID, AmountCents: d.AmountCents,
		ExpectedCloseOn: d.ExpectedCloseOn, Notes: d.Notes, Status: string(d.Status), LostReason: d.LostReason, Position: d.Position,
		ClosedAt: d.ClosedAt, CreatedBy: d.CreatedBy, Now: now})
	if err != nil {
		return wrap("insert deal", err)
	}
	return nil
}

// Deal implements app.Repository.
func (Repo) Deal(ctx context.Context, id uuid.UUID) (domain.Deal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Deal{}, err
	}
	row, err := qs.GetDeal(ctx, sqlcgen.GetDealParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Deal{}, wrap("get deal", err)
	}
	return toDeal(row), nil
}

// LockDeal implements app.Repository.
func (Repo) LockDeal(ctx context.Context, id uuid.UUID) (domain.Deal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Deal{}, err
	}
	row, err := qs.LockDeal(ctx, sqlcgen.LockDealParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Deal{}, wrap("lock deal", err)
	}
	return plainDeal(row), nil
}

// UpdateDeal implements app.Repository.
func (Repo) UpdateDeal(ctx context.Context, id uuid.UUID, f domain.DealFields, version int, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.UpdateDeal(ctx, sqlcgen.UpdateDealParams{Title: f.Title, AmountCents: f.AmountCents, ExpectedCloseOn: f.ExpectedCloseOn,
		Notes: f.Notes, OwnerID: f.OwnerID, Now: now, TenantID: t, ID: id, Version: int32(version)}) //nolint:gosec // versions stay small
	if err != nil {
		return false, wrap("update deal", err)
	}
	return n == 1, nil
}

// MoveDeal implements app.Repository.
func (Repo) MoveDeal(ctx context.Context, id uuid.UUID, m app.Move, version int, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.MoveDeal(ctx, sqlcgen.MoveDealParams{StageID: m.StageID, Status: string(m.Status), Position: m.Position,
		LostReason: m.LostReason, ClosedAt: m.ClosedAt, Now: now, TenantID: t, ID: id, Version: int32(version)}) //nolint:gosec // versions stay small
	if err != nil {
		return false, wrap("move deal", err)
	}
	return n == 1, nil
}

// DeleteDeal implements app.Repository.
func (Repo) DeleteDeal(ctx context.Context, id uuid.UUID, version int) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.DeleteDeal(ctx, sqlcgen.DeleteDealParams{TenantID: t, ID: id, Version: int32(version)}) //nolint:gosec // versions stay small
	if err != nil {
		return false, wrap("delete deal", err)
	}
	return n == 1, nil
}

// Position implements app.Repository.
func (Repo) Position(ctx context.Context, stage, deal uuid.UUID) (float64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	p, err := qs.DealPosition(ctx, sqlcgen.DealPositionParams{TenantID: t, StageID: stage, ID: deal})
	if err != nil {
		return 0, wrap("deal position", err)
	}
	return p, nil
}

// LastPosition implements app.Repository.
func (Repo) LastPosition(ctx context.Context, stage uuid.UUID) (float64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	p, err := qs.LastPosition(ctx, sqlcgen.LastPositionParams{TenantID: t, StageID: stage})
	if err != nil {
		return 0, wrap("last position", err)
	}
	return p, nil
}

func optional(p float64, err error) (*float64, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrap("neighbour", err)
	}
	return &p, nil
}

// Next implements app.Repository.
func (Repo) Next(ctx context.Context, stage uuid.UUID, p float64, moving uuid.UUID) (*float64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	return optional(qs.NextPosition(ctx, sqlcgen.NextPositionParams{TenantID: t, StageID: stage, After: p, Moving: moving}))
}

// Previous implements app.Repository.
func (Repo) Previous(ctx context.Context, stage uuid.UUID, p float64, moving uuid.UUID) (*float64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	return optional(qs.PreviousPosition(ctx, sqlcgen.PreviousPositionParams{TenantID: t, StageID: stage, Before: p, Moving: moving}))
}

// Renumber implements app.Repository.
func (Repo) Renumber(ctx context.Context, stage uuid.UUID) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	if err := qs.RenumberStage(ctx, sqlcgen.RenumberStageParams{TenantID: t, StageID: stage}); err != nil {
		return wrap("renumber stage", err)
	}
	return nil
}

// Totals implements app.Repository.
func (Repo) Totals(ctx context.Context, pipeline uuid.UUID, f app.Filter) ([]app.StageTotal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	since := f.ClosedSince
	rows, err := qs.BoardTotals(ctx, sqlcgen.BoardTotalsParams{TenantID: t, PipelineID: pipeline, ClosedSince: &since, OwnerID: f.OwnerID, Q: f.Q})
	if err != nil {
		return nil, wrap("board totals", err)
	}
	out := make([]app.StageTotal, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.StageTotal{StageID: r.StageID, Count: r.N, Amount: r.Amount})
	}
	return out, nil
}

// Report implements app.Repository.
func (Repo) Report(ctx context.Context, pipeline uuid.UUID, since time.Time) (app.ReportData, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return app.ReportData{}, err
	}
	out := app.ReportData{Reached: map[uuid.UUID]int64{}}
	reached, err := qs.ReportReached(ctx, sqlcgen.ReportReachedParams{TenantID: t, PipelineID: pipeline, Since: since})
	if err != nil {
		return out, wrap("report reached", err)
	}
	for _, r := range reached {
		out.Reached[r.StageID] = r.Reached
	}
	o, err := qs.ReportOutcomes(ctx, sqlcgen.ReportOutcomesParams{TenantID: t, PipelineID: pipeline, Since: since})
	if err != nil {
		return out, wrap("report outcomes", err)
	}
	out.Created, out.Won, out.WonAmount, out.WonDays, out.Lost, out.LostAmount = o.Created, o.Won, o.WonAmount, o.WonDays, o.Lost, o.LostAmount
	reasons, err := qs.ReportLostReasons(ctx, sqlcgen.ReportLostReasonsParams{TenantID: t, PipelineID: pipeline, Since: &since})
	if err != nil {
		return out, wrap("report lost reasons", err)
	}
	for _, r := range reasons {
		out.LostReasons = append(out.LostReasons, app.LostReason{Reason: r.Reason, Count: r.N})
	}
	owners, err := qs.ReportOwners(ctx, sqlcgen.ReportOwnersParams{TenantID: t, PipelineID: pipeline, Since: &since})
	if err != nil {
		return out, wrap("report owners", err)
	}
	for _, r := range owners {
		out.Owners = append(out.Owners, app.OwnerTotal{OwnerID: r.OwnerID, Won: r.Won, WonAmount: r.WonAmount, Open: r.Open, OpenAmount: r.OpenAmount})
	}
	return out, nil
}

// StageDeals implements app.Repository.
func (Repo) StageDeals(ctx context.Context, stage uuid.UUID, f app.Filter, after app.Cursor, limit int) ([]domain.Deal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	since := f.ClosedSince
	rows, err := qs.StageDeals(ctx, sqlcgen.StageDealsParams{TenantID: t, StageID: stage, ClosedSince: &since, OwnerID: f.OwnerID, Q: f.Q,
		AfterPosition: after.Position, AfterID: after.ID, Lim: int32(limit)}) //nolint:gosec // limit is at most 101
	if err != nil {
		return nil, wrap("stage deals", err)
	}
	out := make([]domain.Deal, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDeal(sqlcgen.GetDealRow(r)))
	}
	return out, nil
}

// ContactDeals implements app.Repository.
func (Repo) ContactDeals(ctx context.Context, contact uuid.UUID) ([]domain.Deal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ContactDeals(ctx, sqlcgen.ContactDealsParams{TenantID: t, ContactID: contact})
	if err != nil {
		return nil, wrap("contact deals", err)
	}
	out := make([]domain.Deal, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDeal(sqlcgen.GetDealRow(r)))
	}
	return out, nil
}

// ConversationDeals implements app.Repository.
func (Repo) ConversationDeals(ctx context.Context, conversation uuid.UUID) ([]domain.Deal, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ConversationDeals(ctx, sqlcgen.ConversationDealsParams{TenantID: t, ConversationID: &conversation})
	if err != nil {
		return nil, wrap("conversation deals", err)
	}
	out := make([]domain.Deal, 0, len(rows))
	for _, r := range rows {
		out = append(out, toDeal(sqlcgen.GetDealRow(r)))
	}
	return out, nil
}

// InsertEvent implements app.Repository.
func (Repo) InsertEvent(ctx context.Context, e app.NewEvent) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	err = qs.InsertDealEvent(ctx, sqlcgen.InsertDealEventParams{ID: e.ID, TenantID: t, DealID: e.DealID, Kind: e.Kind,
		FromStage: e.FromStage, ToStage: e.ToStage, ActorID: e.ActorID, At: e.At})
	if err != nil {
		return wrap("insert deal event", err)
	}
	return nil
}

// Events implements app.Repository.
func (Repo) Events(ctx context.Context, deal uuid.UUID) ([]app.Event, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.DealEvents(ctx, sqlcgen.DealEventsParams{TenantID: t, DealID: deal})
	if err != nil {
		return nil, wrap("deal events", err)
	}
	out := make([]app.Event, 0, len(rows))
	for _, r := range rows {
		out = append(out, app.Event{ID: r.ID, Kind: r.Kind, FromStage: r.FromStage, ToStage: r.ToStage, ActorID: r.ActorID, ActorName: r.ActorName, At: r.At})
	}
	return out, nil
}

// ContactExists implements app.Repository.
func (Repo) ContactExists(ctx context.Context, id uuid.UUID) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	ok, err := qs.ContactExists(ctx, sqlcgen.ContactExistsParams{TenantID: t, ID: id})
	if err != nil {
		return false, wrap("contact exists", err)
	}
	return ok, nil
}

// ConversationContact implements app.Repository.
func (Repo) ConversationContact(ctx context.Context, id uuid.UUID) (uuid.UUID, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return uuid.Nil, err
	}
	c, err := qs.ConversationContact(ctx, sqlcgen.ConversationContactParams{TenantID: t, ID: id})
	if err != nil {
		return uuid.Nil, wrap("conversation contact", err)
	}
	return c, nil
}

// IsMember implements app.Repository.
func (Repo) IsMember(ctx context.Context, user uuid.UUID) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	ok, err := qs.IsMember(ctx, sqlcgen.IsMemberParams{TenantID: t, UserID: user})
	if err != nil {
		return false, wrap("is member", err)
	}
	return ok, nil
}
