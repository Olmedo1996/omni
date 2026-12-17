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
)

// Auto is the repository of what automatic assignment reads and changes (spec 0027). It
// has no state.
type Auto struct{}

var _ app.AutoRepository = Auto{}

// WaitingIDs implements app.AutoRepository.
func (Auto) WaitingIDs(ctx context.Context, inbox uuid.UUID, activeSince time.Time, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.WaitingIDs(ctx, sqlcgen.WaitingIDsParams{TenantID: tenant, InboxID: inbox, ActiveSince: activeSince, MaxRows: int32(limit)}) //nolint:gosec // small limit
	if err != nil {
		return nil, fmt.Errorf("conversations: waiting ids: %w", err)
	}
	return ids, nil
}

// MarkTooOld implements app.AutoRepository.
func (Auto) MarkTooOld(ctx context.Context, inbox uuid.UUID, activeSince time.Time) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.MarkTooOld(ctx, sqlcgen.MarkTooOldParams{TenantID: tenant, InboxID: inbox, ActiveSince: activeSince})
	if err != nil {
		return nil, fmt.Errorf("conversations: mark too old: %w", err)
	}
	return ids, nil
}

// LockWaiting implements app.AutoRepository.
func (Auto) LockWaiting(ctx context.Context, id uuid.UUID) (domain.Conversation, *uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, nil, err
	}
	defer cancel()
	c, err := q.LockWaiting(ctx, sqlcgen.LockWaitingParams{TenantID: tenant, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Conversation{}, nil, domain.ErrNotFound
	}
	if err != nil {
		return domain.Conversation{}, nil, fmt.Errorf("conversations: lock waiting: %w", err)
	}
	by, err := q.LastReturnedBy(ctx, sqlcgen.LastReturnedByParams{TenantID: tenant, ConversationID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return toDomain(c), nil, nil
	}
	if err != nil {
		return domain.Conversation{}, nil, fmt.Errorf("conversations: last returned by: %w", err)
	}
	return toDomain(c), by, nil
}

// Loads implements app.AutoRepository.
func (Auto) Loads(ctx context.Context, inbox uuid.UUID, users []uuid.UUID) (map[uuid.UUID]app.Load, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.Loads(ctx, sqlcgen.LoadsParams{TenantID: tenant, InboxID: inbox, UserIds: users})
	if err != nil {
		return nil, fmt.Errorf("conversations: loads: %w", err)
	}
	out := make(map[uuid.UUID]app.Load, len(rows))
	for _, r := range rows {
		out[r.UserID] = app.Load{Total: int(r.Total), InInbox: int(r.InInbox)}
	}
	return out, nil
}

// SetWaitingReason implements app.AutoRepository.
func (Auto) SetWaitingReason(ctx context.Context, id uuid.UUID, reason string) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	n, err := q.SetWaitingReason(ctx, sqlcgen.SetWaitingReasonParams{TenantID: tenant, ID: id, Reason: optString(reason)})
	if err != nil {
		return false, fmt.Errorf("conversations: set waiting reason: %w", err)
	}
	return n > 0, nil
}

// WaitingByInbox implements app.AutoRepository.
func (Auto) WaitingByInbox(ctx context.Context) (map[uuid.UUID]int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.WaitingByInbox(ctx, tenant)
	if err != nil {
		return nil, fmt.Errorf("conversations: waiting by inbox: %w", err)
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, r := range rows {
		out[r.InboxID] = r.Waiting
	}
	return out, nil
}

// LockActiveOwned implements app.AutoRepository.
func (Auto) LockActiveOwned(ctx context.Context, inbox, user uuid.UUID) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.LockActiveOwnedInInbox(ctx, sqlcgen.LockActiveOwnedInInboxParams{TenantID: tenant, InboxID: inbox, UserID: &user})
	if err != nil {
		return nil, fmt.Errorf("conversations: lock owned in inbox: %w", err)
	}
	out := make([]domain.Conversation, len(rows))
	for i, r := range rows {
		out[i] = toDomain(r)
	}
	return out, nil
}

// ListWaiting implements app.AutoRepository.
func (Auto) ListWaiting(ctx context.Context, inbox uuid.UUID, limit int) ([]domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListWaiting(ctx, sqlcgen.ListWaitingParams{TenantID: tenant, InboxID: inbox, MaxRows: int32(limit)}) //nolint:gosec // small limit
	if err != nil {
		return nil, fmt.Errorf("conversations: list waiting: %w", err)
	}
	out := make([]domain.Conversation, len(rows))
	for i, r := range rows {
		out[i] = toDomain(r)
	}
	return out, nil
}
