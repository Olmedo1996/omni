package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// StartFlow makes an active conversation without an owner nor the assistant pending for the
// run of a flow (spec 0063). The caller holds the row lock.
func (Repo) StartFlow(ctx context.Context, id, run uuid.UUID, name string, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.StartFlow(ctx, sqlcgen.StartFlowParams{RunID: run, FlowName: name, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "start flow")
	}
	return toDomain(row), nil
}

// EndFlow opens in the queue a conversation the run attends. The caller holds the row lock.
func (Repo) EndFlow(ctx context.Context, id, run uuid.UUID, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.EndFlow(ctx, sqlcgen.EndFlowParams{Now: now, TenantID: tenant, ID: id, RunID: run})
	if err != nil {
		return domain.Conversation{}, notFound(err, "end flow")
	}
	return toDomain(row), nil
}
