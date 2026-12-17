// Package postgres implements the persistence of availability (spec 0027) with sqlc. Every
// method runs in the transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/assignments/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/assignments/app"
	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the availability repository. It has no state.
type Repo struct{}

var _ app.Repository = Repo{}

func querier(ctx context.Context, global bool) (*sqlcgen.Queries, uuid.UUID, context.Context, context.CancelFunc, error) {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok && !global {
		return nil, uuid.Nil, ctx, func() {}, ptenancy.ErrNoTenant
	}
	t, err := tx.From(ctx)
	if err != nil {
		return nil, uuid.Nil, ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return sqlcgen.New(t), tenant, ctx, cancel, nil
}

func toDomain(r sqlcgen.AgentAvailability) domain.Availability {
	return domain.Availability{UserID: r.UserID, Status: domain.Status(r.Status), LastSeenAt: r.LastSeenAt, LastAutoAssignedAt: r.LastAutoAssignedAt}
}

func online(user uuid.UUID) domain.Availability {
	return domain.Availability{UserID: user, Status: domain.StatusOnline}
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, user uuid.UUID) (domain.Availability, error) {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return domain.Availability{}, err
	}
	defer cancel()
	r, err := q.GetAvailability(ctx, sqlcgen.GetAvailabilityParams{TenantID: tenant, UserID: user})
	if errors.Is(err, pgx.ErrNoRows) {
		return online(user), nil
	}
	if err != nil {
		return domain.Availability{}, fmt.Errorf("assignments: get availability: %w", err)
	}
	return toDomain(r), nil
}

// Set implements app.Repository.
func (Repo) Set(ctx context.Context, user uuid.UUID, s domain.Status, now time.Time) (domain.Availability, error) {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return domain.Availability{}, err
	}
	defer cancel()
	r, err := q.SetAvailability(ctx, sqlcgen.SetAvailabilityParams{TenantID: tenant, UserID: user, Status: string(s), Now: now})
	if err != nil {
		return domain.Availability{}, fmt.Errorf("assignments: set availability: %w", err)
	}
	return toDomain(r), nil
}

// Ensure implements app.Repository.
func (Repo) Ensure(ctx context.Context, users []uuid.UUID, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.EnsureAvailability(ctx, sqlcgen.EnsureAvailabilityParams{TenantID: tenant, UserIds: users, Now: now}); err != nil {
		return fmt.Errorf("assignments: ensure availability: %w", err)
	}
	return nil
}

// Heartbeat implements app.Repository.
func (Repo) Heartbeat(ctx context.Context, users []uuid.UUID, now, staleBefore time.Time) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.Heartbeat(ctx, sqlcgen.HeartbeatParams{TenantID: tenant, UserIds: users, Now: now, StaleBefore: staleBefore})
	if err != nil {
		return nil, fmt.Errorf("assignments: heartbeat: %w", err)
	}
	var out []uuid.UUID
	for _, r := range rows {
		if r.CameOnline && domain.Status(r.Status) == domain.StatusOnline {
			out = append(out, r.UserID)
		}
	}
	return out, nil
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, users []uuid.UUID) ([]domain.Availability, error) {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListAvailability(ctx, sqlcgen.ListAvailabilityParams{TenantID: tenant, UserIds: users})
	if err != nil {
		return nil, fmt.Errorf("assignments: list availability: %w", err)
	}
	found := make(map[uuid.UUID]sqlcgen.AgentAvailability, len(rows))
	for _, r := range rows {
		found[r.UserID] = r
	}
	out := make([]domain.Availability, len(users))
	for i, u := range users {
		if r, ok := found[u]; ok {
			out[i] = toDomain(r)
		} else {
			out[i] = online(u)
		}
	}
	return out, nil
}

// Lock implements app.Repository.
func (Repo) Lock(ctx context.Context, user uuid.UUID) (domain.Availability, error) {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return domain.Availability{}, err
	}
	defer cancel()
	r, err := q.LockAvailability(ctx, sqlcgen.LockAvailabilityParams{TenantID: tenant, UserID: user})
	if err != nil {
		return domain.Availability{}, fmt.Errorf("assignments: lock availability: %w", err)
	}
	return toDomain(r), nil
}

// MarkAutoAssigned implements app.Repository.
func (Repo) MarkAutoAssigned(ctx context.Context, user uuid.UUID, now time.Time) error {
	q, tenant, ctx, cancel, err := querier(ctx, false)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkAutoAssigned(ctx, sqlcgen.MarkAutoAssignedParams{TenantID: tenant, UserID: user, Now: now}); err != nil {
		return fmt.Errorf("assignments: mark auto assigned: %w", err)
	}
	return nil
}

// TenantIDs implements app.Repository.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	q, _, ctx, cancel, err := querier(ctx, true)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.ListTenantIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("assignments: list companies: %w", err)
	}
	return ids, nil
}
