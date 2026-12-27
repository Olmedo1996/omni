// Package postgres implements the persistence of flows with sqlc. Every method runs in the
// transaction of the context (tx.From), whose company comes from the context, so row level
// security applies on top of the company each query names.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/flows/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/flows/app"
	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 10 * time.Second

// Repo is the repository of the module.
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
	return fmt.Errorf("flows: %s: %w", what, err)
}

// prep opens the queries and reads the company of ctx.
func prep(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, uuid.UUID, error) {
	ctx, cancel, qs, err := q(ctx)
	if err != nil {
		return ctx, cancel, nil, uuid.Nil, err
	}
	t, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ctx, cancel, nil, uuid.Nil, ptenancy.ErrNoTenant
	}
	return ctx, cancel, qs, t, nil
}

func graphOf(raw []byte) (domain.Graph, error) {
	var g domain.Graph
	if err := json.Unmarshal(raw, &g); err != nil {
		return domain.Graph{}, fmt.Errorf("flows: graph: %w", err)
	}
	if g.Nodes == nil {
		g.Nodes = []domain.Node{}
	}
	if g.Edges == nil {
		g.Edges = []domain.Edge{}
	}
	return g, nil
}

func toFlow(r sqlcgen.Flow) (domain.Flow, error) {
	g, err := graphOf(r.Draft)
	if err != nil {
		return domain.Flow{}, err
	}
	return domain.Flow{
		ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description, Draft: g, Version: int(r.Version),
		PublishedVersionID: r.PublishedVersionID, ArchivedAt: r.ArchivedAt, CreatedBy: r.CreatedBy,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

// withNumber reads the number of the published version.
func withNumber(ctx context.Context, qs *sqlcgen.Queries, tenant uuid.UUID, f domain.Flow) (domain.Flow, error) {
	if f.PublishedVersionID == nil {
		return f, nil
	}
	v, err := qs.GetVersion(ctx, sqlcgen.GetVersionParams{TenantID: tenant, ID: *f.PublishedVersionID})
	if err != nil {
		return f, wrap("published version", err)
	}
	f.PublishedNumber = int(v.Number)
	return f, nil
}

// CreateFlow implements app.Repository.
func (Repo) CreateFlow(ctx context.Context, f domain.Flow) (domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Flow{}, err
	}
	draft, err := json.Marshal(f.Draft)
	if err != nil {
		return domain.Flow{}, err
	}
	r, err := qs.CreateFlow(ctx, sqlcgen.CreateFlowParams{ID: f.ID, TenantID: t, Name: f.Name, Description: f.Description,
		Draft: draft, CreatedBy: f.CreatedBy, Now: f.CreatedAt})
	if err != nil {
		return domain.Flow{}, wrap("create", err)
	}
	return toFlow(r)
}

// GetFlow implements app.Repository.
func (Repo) GetFlow(ctx context.Context, id uuid.UUID) (domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Flow{}, err
	}
	r, err := qs.GetFlow(ctx, sqlcgen.GetFlowParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Flow{}, wrap("get", err)
	}
	f, err := toFlow(r)
	if err != nil {
		return f, err
	}
	return withNumber(ctx, qs, t, f)
}

// LockFlow implements app.Repository.
func (Repo) LockFlow(ctx context.Context, id uuid.UUID) (domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Flow{}, err
	}
	r, err := qs.LockFlow(ctx, sqlcgen.LockFlowParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Flow{}, wrap("lock", err)
	}
	f, err := toFlow(r)
	if err != nil {
		return f, err
	}
	return withNumber(ctx, qs, t, f)
}

// ListFlows implements app.Repository.
func (Repo) ListFlows(ctx context.Context, archived bool) ([]domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ListFlows(ctx, sqlcgen.ListFlowsParams{TenantID: t, Archived: archived})
	if err != nil {
		return nil, wrap("list", err)
	}
	out := make([]domain.Flow, 0, len(rows))
	for _, r := range rows {
		f, err := toFlow(sqlcgen.Flow{ID: r.ID, TenantID: r.TenantID, Name: r.Name, Description: r.Description, Draft: r.Draft,
			Version: r.Version, PublishedVersionID: r.PublishedVersionID, ArchivedAt: r.ArchivedAt, CreatedBy: r.CreatedBy,
			CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt})
		if err != nil {
			return nil, err
		}
		if r.PublishedNumber != nil {
			f.PublishedNumber = int(*r.PublishedNumber)
		}
		f.ActiveRuns = r.ActiveRuns
		out = append(out, f)
	}
	return out, nil
}

// UpdateFlow implements app.Repository.
func (Repo) UpdateFlow(ctx context.Context, id uuid.UUID, name, description string, draft domain.Graph, now time.Time) (domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Flow{}, err
	}
	raw, err := json.Marshal(draft)
	if err != nil {
		return domain.Flow{}, err
	}
	r, err := qs.UpdateFlow(ctx, sqlcgen.UpdateFlowParams{Name: name, Description: description, Draft: raw, Now: now, TenantID: t, ID: id})
	if err != nil {
		return domain.Flow{}, wrap("update", err)
	}
	f, err := toFlow(r)
	if err != nil {
		return f, err
	}
	return withNumber(ctx, qs, t, f)
}

// SetArchived implements app.Repository.
func (Repo) SetArchived(ctx context.Context, id uuid.UUID, at *time.Time, now time.Time) (domain.Flow, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Flow{}, err
	}
	r, err := qs.SetArchived(ctx, sqlcgen.SetArchivedParams{ArchivedAt: at, Now: now, TenantID: t, ID: id})
	if err != nil {
		return domain.Flow{}, wrap("archive", err)
	}
	f, err := toFlow(r)
	if err != nil {
		return f, err
	}
	return withNumber(ctx, qs, t, f)
}

// DeleteFlow implements app.Repository.
func (Repo) DeleteFlow(ctx context.Context, id uuid.UUID) error {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	n, err := qs.DeleteFlow(ctx, sqlcgen.DeleteFlowParams{TenantID: t, ID: id})
	if err != nil {
		return wrap("delete", err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// CountRuns implements app.Repository.
func (Repo) CountRuns(ctx context.Context, flow uuid.UUID) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.CountRuns(ctx, sqlcgen.CountRunsParams{TenantID: t, FlowID: flow})
	if err != nil {
		return 0, wrap("count runs", err)
	}
	return n, nil
}

func toVersion(r sqlcgen.FlowVersion) (domain.Version, error) {
	g, err := graphOf(r.Graph)
	if err != nil {
		return domain.Version{}, err
	}
	return domain.Version{ID: r.ID, TenantID: r.TenantID, FlowID: r.FlowID, Number: int(r.Number), Name: r.Name, Graph: g,
		PublishedBy: r.PublishedBy, PublishedAt: r.PublishedAt}, nil
}

// Publish implements app.Repository.
func (Repo) Publish(ctx context.Context, v domain.Version, now time.Time) (domain.Version, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Version{}, err
	}
	n, err := qs.NextVersionNumber(ctx, sqlcgen.NextVersionNumberParams{TenantID: t, FlowID: v.FlowID})
	if err != nil {
		return domain.Version{}, wrap("next version", err)
	}
	graph, err := json.Marshal(v.Graph)
	if err != nil {
		return domain.Version{}, err
	}
	r, err := qs.InsertVersion(ctx, sqlcgen.InsertVersionParams{ID: v.ID, TenantID: t, FlowID: v.FlowID, Number: n, Name: v.Name,
		Graph: graph, PublishedBy: v.PublishedBy, Now: now})
	if err != nil {
		return domain.Version{}, wrap("insert version", err)
	}
	vid := r.ID
	if _, err := qs.SetPublished(ctx, sqlcgen.SetPublishedParams{VersionID: &vid, Now: now, TenantID: t, ID: v.FlowID}); err != nil {
		return domain.Version{}, wrap("set published", err)
	}
	return toVersion(r)
}

// GetVersion implements app.Repository.
func (Repo) GetVersion(ctx context.Context, id uuid.UUID) (domain.Version, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Version{}, err
	}
	r, err := qs.GetVersion(ctx, sqlcgen.GetVersionParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Version{}, wrap("get version", err)
	}
	return toVersion(r)
}

func toRun(r sqlcgen.FlowRun) (domain.Run, error) {
	answers := map[string]string{}
	if len(r.Answers) > 0 {
		if err := json.Unmarshal(r.Answers, &answers); err != nil {
			return domain.Run{}, fmt.Errorf("flows: answers: %w", err)
		}
	}
	reason := ""
	if r.Reason != nil {
		reason = *r.Reason
	}
	return domain.Run{
		ID: r.ID, TenantID: r.TenantID, FlowID: r.FlowID, VersionID: r.VersionID, ConversationID: r.ConversationID,
		State: r.State, NodeID: r.NodeID, Waiting: r.Waiting, WaitUntil: r.WaitUntil, Retries: int(r.Retries),
		ReadSeq: r.ReadSeq, Steps: int(r.Steps), Answers: answers, Reason: reason, StartedAt: r.StartedAt, EndedAt: r.EndedAt,
	}, nil
}

// InsertRun implements app.Repository.
func (Repo) InsertRun(ctx context.Context, r domain.Run) (domain.Run, bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Run{}, false, err
	}
	row, err := qs.InsertRun(ctx, sqlcgen.InsertRunParams{ID: r.ID, TenantID: t, FlowID: r.FlowID, VersionID: r.VersionID,
		ConversationID: r.ConversationID, NodeID: r.NodeID, Now: r.StartedAt})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Run{}, false, nil // the conversation already has an active run
	}
	if err != nil {
		return domain.Run{}, false, wrap("insert run", err)
	}
	out, err := toRun(row)
	return out, err == nil, err
}

// LockRun implements app.Repository.
func (Repo) LockRun(ctx context.Context, id uuid.UUID) (domain.Run, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return domain.Run{}, err
	}
	r, err := qs.LockRun(ctx, sqlcgen.LockRunParams{TenantID: t, ID: id})
	if err != nil {
		return domain.Run{}, wrap("lock run", err)
	}
	return toRun(r)
}

// SaveRun implements app.Repository.
func (Repo) SaveRun(ctx context.Context, r domain.Run) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	answers, err := json.Marshal(r.Answers)
	if err != nil {
		return false, err
	}
	var reason *string
	if r.Reason != "" {
		reason = &r.Reason
	}
	_, err = qs.SaveRun(ctx, sqlcgen.SaveRunParams{State: r.State, NodeID: r.NodeID, Waiting: r.Waiting,
		Retries: int16(min(r.Retries, 100)), WaitUntil: r.WaitUntil, ReadSeq: r.ReadSeq, Steps: int32(min(r.Steps, 1<<30)), //nolint:gosec // bounded above
		Answers: answers, Reason: reason, EndedAt: r.EndedAt, TenantID: t, ID: r.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, wrap("save run", err)
	}
	return true, nil
}

// EndRun implements app.Repository.
func (Repo) EndRun(ctx context.Context, id uuid.UUID, state, reason string, now time.Time) (bool, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	n, err := qs.EndRun(ctx, sqlcgen.EndRunParams{State: state, Reason: &reason, Now: now, TenantID: t, ID: id})
	if err != nil {
		return false, wrap("end run", err)
	}
	return n > 0, nil
}

// Tenants implements app.Repository.
func (Repo) Tenants(ctx context.Context) ([]uuid.UUID, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ids, err := qs.Tenants(ctx)
	if err != nil {
		return nil, wrap("tenants", err)
	}
	return ids, nil
}

// DueRuns implements app.Repository.
func (Repo) DueRuns(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	ids, err := qs.DueRuns(ctx, sqlcgen.DueRunsParams{TenantID: t, Now: now, Lim: int32(min(limit, 10000))}) //nolint:gosec // bounded above
	if err != nil {
		return nil, wrap("due runs", err)
	}
	return ids, nil
}

// PurgeRuns implements app.Repository.
func (Repo) PurgeRuns(ctx context.Context, before time.Time, limit int) (int64, error) {
	ctx, cancel, qs, t, err := prep(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.PurgeRuns(ctx, sqlcgen.PurgeRunsParams{TenantID: t, Before: before, Lim: int32(min(limit, 100000))}) //nolint:gosec // bounded above
	if err != nil {
		return 0, wrap("purge runs", err)
	}
	return n, nil
}
