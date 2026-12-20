package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/channels/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/channels/app"
)

// PullRepo is the persistence of pull states (spec 0035). It has no state.
type PullRepo struct{}

var _ app.PullRepository = PullRepo{}

// EnsurePullStates implements app.PullRepository.
func (PullRepo) EnsurePullStates(ctx context.Context, providers []string) error {
	q, tenant, err := querier(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	if err := q.EnsurePullStates(ctx, sqlcgen.EnsurePullStatesParams{TenantID: tenant, Providers: providers}); err != nil {
		return fmt.Errorf("channels: ensure pull states: %w", err)
	}
	return nil
}

// ClaimPullStates implements app.PullRepository.
func (PullRepo) ClaimPullStates(ctx context.Context, now, leaseUntil time.Time, limit int) ([]uuid.UUID, error) {
	q, tenant, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := q.ClaimPullStates(ctx, sqlcgen.ClaimPullStatesParams{TenantID: tenant, Now: now, LeaseUntil: leaseUntil, MaxRows: int32(limit)}) //nolint:gosec // bounded by app.PullBatch
	if err != nil {
		return nil, fmt.Errorf("channels: claim pull states: %w", err)
	}
	return ids, nil
}

// GetPullState implements app.PullRepository. A missing row is a state never read.
func (PullRepo) GetPullState(ctx context.Context, connection uuid.UUID) (app.PullState, error) {
	q, tenant, err := querier(ctx)
	if err != nil {
		return app.PullState{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	row, err := q.GetPullState(ctx, sqlcgen.GetPullStateParams{TenantID: tenant, ConnectionID: connection})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return app.PullState{}, nil
	case err != nil:
		return app.PullState{}, fmt.Errorf("channels: get pull state: %w", err)
	}
	return app.PullState{UIDValidity: row.UidValidity.Int64, NextUID: row.NextUid.Int64,
		LastMessageAt: row.LastMessageAt, LoginFailures: int(row.LoginFailures)}, nil
}

// SavePullState implements app.PullRepository.
func (PullRepo) SavePullState(ctx context.Context, connection uuid.UUID, s app.PullState, lastError string, now, next time.Time) error {
	q, tenant, err := querier(ctx)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	p := sqlcgen.SavePullStateParams{TenantID: tenant, ConnectionID: connection, LastMessageAt: s.LastMessageAt,
		LoginFailures: int32(min(s.LoginFailures, 1000)), Now: now, NextPollAt: next} //nolint:gosec // clamped
	if s.UIDValidity > 0 && s.NextUID > 0 {
		p.UidValidity = pgtype.Int8{Int64: s.UIDValidity, Valid: true}
		p.NextUid = pgtype.Int8{Int64: s.NextUID, Valid: true}
	}
	if lastError != "" {
		p.LastError = &lastError
	}
	if err := q.SavePullState(ctx, p); err != nil {
		return fmt.Errorf("channels: save pull state: %w", err)
	}
	return nil
}
