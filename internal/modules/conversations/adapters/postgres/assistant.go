package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
)

// StartAssistant implements app.Repository (spec 0048).
func (Repo) StartAssistant(ctx context.Context, id uuid.UUID, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.StartAssistant(ctx, sqlcgen.StartAssistantParams{Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "start assistant")
	}
	return toDomain(row), nil
}

// AssistantReplied implements app.Repository (spec 0048).
func (Repo) AssistantReplied(ctx context.Context, id uuid.UUID, seq int64, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.AssistantReplied(ctx, sqlcgen.AssistantRepliedParams{Seq: seq, Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "count assistant reply")
	}
	return toDomain(row), nil
}

// EndAssistant implements app.Repository (spec 0048).
func (Repo) EndAssistant(ctx context.Context, id uuid.UUID, now time.Time) (domain.Conversation, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return domain.Conversation{}, err
	}
	defer cancel()
	row, err := q.EndAssistant(ctx, sqlcgen.EndAssistantParams{Now: now, TenantID: tenant, ID: id})
	if err != nil {
		return domain.Conversation{}, notFound(err, "end assistant")
	}
	return toDomain(row), nil
}

// LastOwnershipKind implements app.Repository (spec 0048); "" when the owner never changed.
func (Repo) LastOwnershipKind(ctx context.Context, id uuid.UUID) (string, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return "", err
	}
	defer cancel()
	kind, err := q.LastOwnershipKind(ctx, sqlcgen.LastOwnershipKindParams{TenantID: tenant, ConversationID: id})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("conversations: last ownership: %w", err)
	}
	return kind, nil
}

// AssistantAttended implements app.Repository (spec 0064): whether the assistant attended
// the conversation since it was last created or reopened.
func (Repo) AssistantAttended(ctx context.Context, id uuid.UUID) (bool, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return false, err
	}
	defer cancel()
	ok, err := q.AssistantAttendedThisCycle(ctx, sqlcgen.AssistantAttendedThisCycleParams{TenantID: tenant, ConversationID: id})
	if err != nil {
		return false, fmt.Errorf("conversations: assistant attended: %w", err)
	}
	return ok, nil
}
