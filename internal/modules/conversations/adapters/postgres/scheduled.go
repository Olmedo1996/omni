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

// Scheduled implements app.ScheduledRepository (spec 0083).
type Scheduled struct{}

var _ app.ScheduledRepository = Scheduled{}

func toScheduled(r sqlcgen.ScheduledMessage) domain.Scheduled {
	m := domain.Scheduled{
		ID: r.ID, ConversationID: r.ConversationID, AuthorID: r.AuthorID, Body: r.Body, Format: domain.BodyFormat(r.Format),
		SendAt: r.SendAt, CancelOnReply: r.CancelOnReply, Status: domain.ScheduledStatus(r.Status), MessageID: r.MessageID,
		ClientID: r.ClientID, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.Reason != nil {
		m.Reason = *r.Reason
	}
	return m
}

func oneScheduled(what string, r sqlcgen.ScheduledMessage, err error) (domain.Scheduled, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Scheduled{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Scheduled{}, fmt.Errorf("conversations: %s: %w", what, err)
	}
	return toScheduled(r), nil
}

// InsertScheduled implements app.ScheduledRepository; false when the client id was taken.
func (Scheduled) InsertScheduled(ctx context.Context, m domain.Scheduled) (domain.Scheduled, bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, false, err
	}
	defer cancel()
	r, err := q.InsertScheduled(ctx, sqlcgen.InsertScheduledParams{
		TenantID: tenant, ID: m.ID, ConversationID: m.ConversationID, AuthorID: m.AuthorID, Body: m.Body, Format: string(m.Format),
		SendAt: m.SendAt, CancelOnReply: m.CancelOnReply, ClientID: m.ClientID, Now: m.CreatedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		prev, err := q.ScheduledByClientID(ctx, sqlcgen.ScheduledByClientIDParams{TenantID: tenant, ConversationID: m.ConversationID, ClientID: m.ClientID})
		out, err := oneScheduled("scheduled by client id", prev, err)
		return out, false, err
	}
	out, err := oneScheduled("insert scheduled", r, err)
	return out, err == nil, err
}

// ScheduledByClientID implements app.ScheduledRepository.
func (Scheduled) ScheduledByClientID(ctx context.Context, conversation uuid.UUID, clientID string) (domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	defer cancel()
	r, err := q.ScheduledByClientID(ctx, sqlcgen.ScheduledByClientIDParams{TenantID: tenant, ConversationID: conversation, ClientID: clientID})
	return oneScheduled("scheduled by client id", r, err)
}

// GetScheduled implements app.ScheduledRepository.
func (Scheduled) GetScheduled(ctx context.Context, id uuid.UUID) (domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	defer cancel()
	r, err := q.GetScheduled(ctx, sqlcgen.GetScheduledParams{TenantID: tenant, ID: id})
	return oneScheduled("get scheduled", r, err)
}

// LockScheduled implements app.ScheduledRepository.
func (Scheduled) LockScheduled(ctx context.Context, id uuid.UUID) (domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	defer cancel()
	r, err := q.LockScheduled(ctx, sqlcgen.LockScheduledParams{TenantID: tenant, ID: id})
	return oneScheduled("lock scheduled", r, err)
}

// ListScheduled implements app.ScheduledRepository.
func (Scheduled) ListScheduled(ctx context.Context, conversation uuid.UUID, since time.Time) ([]domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ListScheduled(ctx, sqlcgen.ListScheduledParams{TenantID: tenant, ConversationID: conversation, Since: since})
	if err != nil {
		return nil, fmt.Errorf("conversations: list scheduled: %w", err)
	}
	out := make([]domain.Scheduled, len(rows))
	for i, r := range rows {
		out[i] = toScheduled(r)
	}
	return out, nil
}

// CountPendingScheduled implements app.ScheduledRepository.
func (Scheduled) CountPendingScheduled(ctx context.Context, conversation uuid.UUID) (int, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountPendingScheduled(ctx, sqlcgen.CountPendingScheduledParams{TenantID: tenant, ConversationID: conversation})
	if err != nil {
		return 0, fmt.Errorf("conversations: count scheduled: %w", err)
	}
	return int(n), nil
}

// UpdateScheduled implements app.ScheduledRepository; a version or state that changed is
// ErrVersionConflict.
func (Scheduled) UpdateScheduled(ctx context.Context, id uuid.UUID, in domain.ScheduleInput, version int32, now time.Time) (domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	defer cancel()
	r, err := q.UpdateScheduled(ctx, sqlcgen.UpdateScheduledParams{
		Body: in.Body, Format: string(in.Format), SendAt: in.SendAt, CancelOnReply: in.CancelOnReply, Now: now,
		TenantID: tenant, ID: id, Version: version,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Scheduled{}, domain.ErrVersionConflict
	}
	return oneScheduled("update scheduled", r, err)
}

// FinishScheduled implements app.ScheduledRepository.
func (Scheduled) FinishScheduled(ctx context.Context, id uuid.UUID, status domain.ScheduledStatus, reason string, message *uuid.UUID, now time.Time) (domain.Scheduled, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Scheduled{}, err
	}
	defer cancel()
	var why *string
	if reason != "" {
		why = &reason
	}
	r, err := q.FinishScheduled(ctx, sqlcgen.FinishScheduledParams{
		Status: string(status), Reason: why, MessageID: message, Now: now, TenantID: tenant, ID: id,
	})
	return oneScheduled("finish scheduled", r, err)
}

// DueScheduled implements app.ScheduledRepository.
func (Scheduled) DueScheduled(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.DueScheduled(ctx, sqlcgen.DueScheduledParams{TenantID: tenant, Now: now, Max: int32(min(limit, 500))}) //nolint:gosec // bounded above
	if err != nil {
		return nil, fmt.Errorf("conversations: due scheduled: %w", err)
	}
	return ids, nil
}

// RepliedSince implements app.ScheduledRepository.
func (Scheduled) RepliedSince(ctx context.Context, conversation uuid.UUID, since time.Time) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	ok, err := q.RepliedSince(ctx, sqlcgen.RepliedSinceParams{TenantID: tenant, ConversationID: conversation, Since: since})
	if err != nil {
		return false, fmt.Errorf("conversations: replied since: %w", err)
	}
	return ok, nil
}
