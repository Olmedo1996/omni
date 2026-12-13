// Package postgres implements the channels persistence port with sqlc. Every method runs
// in the transaction of the context (tx.From), so row level security applies, and for the
// company of the context: the tenant never comes from an argument.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/channels/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the receipts repository. It has no state.
type Repo struct{}

var _ app.Repository = Repo{}

func querier(ctx context.Context) (*sqlcgen.Queries, uuid.UUID, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return nil, uuid.Nil, ptenancy.ErrNoTenant
	}
	t, err := tx.From(ctx)
	if err != nil {
		return nil, uuid.Nil, err
	}
	return sqlcgen.New(t), tenant, nil
}

// InsertReceipt implements app.Repository: ON CONFLICT DO NOTHING returns no row for a
// duplicate and the transaction stays usable.
func (Repo) InsertReceipt(ctx context.Context, r app.NewReceipt) (bool, error) {
	q, tenant, err := querier(ctx)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	_, err = q.InsertReceipt(ctx, sqlcgen.InsertReceiptParams{
		ID: r.ID, TenantID: tenant, ConnectionID: r.ConnectionID, ProviderEventID: r.EventID,
		Kind: string(r.Kind), Event: r.Event, Now: r.Now,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("channels: insert receipt: %w", err)
	}
	return true, nil
}

// LockReceipt implements app.Repository.
func (Repo) LockReceipt(ctx context.Context, id uuid.UUID) (app.Receipt, error) {
	q, tenant, err := querier(ctx)
	if err != nil {
		return app.Receipt{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	row, err := q.LockReceipt(ctx, sqlcgen.LockReceiptParams{TenantID: tenant, ID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return app.Receipt{}, app.ErrNoReceipt
	case err != nil:
		return app.Receipt{}, fmt.Errorf("channels: lock receipt: %w", err)
	}
	r := app.Receipt{ID: row.ID, ConnectionID: row.ConnectionID, Kind: domain.Kind(row.Kind), Status: row.Status}
	if err := json.Unmarshal(row.Event, &r.Event); err != nil {
		return app.Receipt{}, errors.New("channels: damaged receipt event")
	}
	return r, nil
}

// FinishReceipt implements app.Repository.
func (Repo) FinishReceipt(ctx context.Context, id uuid.UUID, status, outcome string, now time.Time) error {
	q, tenant, err := querier(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	if err := q.FinishReceipt(ctx, sqlcgen.FinishReceiptParams{
		Status: status, Outcome: &outcome, Now: &now, TenantID: tenant, ID: id,
	}); err != nil {
		return fmt.Errorf("channels: finish receipt: %w", err)
	}
	return nil
}

// TenantIDs implements app.Repository. It runs in a global transaction.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("channels: list tenants: %w", err)
	}
	return ids, nil
}

// PurgeReceipts implements app.Repository.
func (Repo) PurgeReceipts(ctx context.Context, before time.Time, batch int) (int64, error) {
	q, tenant, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	n, err := q.PurgeReceipts(ctx, sqlcgen.PurgeReceiptsParams{TenantID: tenant, Before: before, Batch: int32(batch)}) //nolint:gosec // batch is the constant purgeBatch
	if err != nil {
		return 0, fmt.Errorf("channels: purge receipts: %w", err)
	}
	return n, nil
}
