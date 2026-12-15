package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Bulk is the repository of bulk operations (spec 0026). It has no state.
type Bulk struct{}

var _ app.BulkRepository = Bulk{}

// InsertOperation stores the operation unless its key was used.
func (Bulk) InsertOperation(ctx context.Context, op app.BulkOperation) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	n, err := q.InsertBulkOperation(ctx, sqlcgen.InsertBulkOperationParams{
		ID: op.ID, TenantID: tenant, IdempotencyKey: op.Key, ActorUserID: op.Actor, Action: op.Action,
		RequestHash: op.RequestHash, Total: int32(op.Total), CreatedAt: op.CreatedAt, //nolint:gosec // at most 100
	})
	if err != nil {
		return false, fmt.Errorf("insert bulk operation: %w", err)
	}
	return n == 1, nil
}

// OperationByKey returns the operation of the key.
func (Bulk) OperationByKey(ctx context.Context, key string) (app.BulkOperation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return app.BulkOperation{}, err
	}
	defer cancel()
	r, err := q.GetBulkOperationByKey(ctx, sqlcgen.GetBulkOperationByKeyParams{TenantID: tenant, IdempotencyKey: key})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return app.BulkOperation{}, domain.ErrNotFound
	case err != nil:
		return app.BulkOperation{}, fmt.Errorf("get bulk operation: %w", err)
	}
	return app.BulkOperation{
		ID: r.ID, Actor: r.ActorUserID, Key: key, Action: r.Action, RequestHash: r.RequestHash, Total: int(r.Total),
	}, nil
}

// Item returns the stored outcome of a conversation in an operation.
func (Bulk) Item(ctx context.Context, op, conversation uuid.UUID) (string, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return "", err
	}
	defer cancel()
	out, err := q.GetBulkItem(ctx, sqlcgen.GetBulkItemParams{TenantID: tenant, OperationID: op, ConversationID: conversation})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", domain.ErrNotFound
	case err != nil:
		return "", fmt.Errorf("get bulk item: %w", err)
	}
	return out, nil
}

// InsertItem stores the outcome of a conversation in an operation.
func (Bulk) InsertItem(ctx context.Context, op, conversation uuid.UUID, outcome string, at time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if _, err := q.InsertBulkItem(ctx, sqlcgen.InsertBulkItemParams{
		TenantID: tenant, OperationID: op, ConversationID: conversation, Outcome: outcome, CreatedAt: at,
	}); err != nil {
		return fmt.Errorf("insert bulk item: %w", err)
	}
	return nil
}

// Purge deletes the operations of the company created before.
func (Bulk) Purge(ctx context.Context, before time.Time) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.PurgeBulkOperations(ctx, sqlcgen.PurgeBulkOperationsParams{TenantID: tenant, Before: before})
	if err != nil {
		return 0, fmt.Errorf("purge bulk operations: %w", err)
	}
	return n, nil
}

// TenantIDs lists every company, in a transaction without company.
func (Bulk) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDsForBulkPurge(ctx)
	if err != nil {
		return nil, fmt.Errorf("list companies: %w", err)
	}
	return ids, nil
}
