package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/conversations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
)

// Retention implements app.RetentionRepository (spec 0085).
type Retention struct{}

var _ app.RetentionRepository = Retention{}

// CountConversations implements app.RetentionRepository.
func (Retention) CountConversations(ctx context.Context, before time.Time, keepTag string) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountRetainedConversations(ctx, sqlcgen.CountRetainedConversationsParams{TenantID: tenant, Before: &before, KeepTag: keepTag})
	if err != nil {
		return 0, fmt.Errorf("conversations: count retained: %w", err)
	}
	return n, nil
}

// DeleteConversations implements app.RetentionRepository.
func (Retention) DeleteConversations(ctx context.Context, before time.Time, keepTag string, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	ids, err := q.DeleteRetainedConversations(ctx, sqlcgen.DeleteRetainedConversationsParams{
		TenantID: tenant, Before: &before, KeepTag: keepTag, Max: int32(min(limit, 1000)), //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: delete retained: %w", err)
	}
	return ids, nil
}

// CountFiles implements app.RetentionRepository.
func (Retention) CountFiles(ctx context.Context, before time.Time, keepTag string) (int64, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return 0, err
	}
	defer cancel()
	n, err := q.CountExpiredFiles(ctx, sqlcgen.CountExpiredFilesParams{TenantID: tenant, Before: before, KeepTag: keepTag})
	if err != nil {
		return 0, fmt.Errorf("conversations: count expired files: %w", err)
	}
	return n, nil
}

// ExpiredFileMessages implements app.RetentionRepository.
func (Retention) ExpiredFileMessages(ctx context.Context, before time.Time, keepTag string, limit int) ([]uuid.UUID, error) {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return nil, err
	}
	defer cancel()
	rows, err := q.ExpiredFileMessages(ctx, sqlcgen.ExpiredFileMessagesParams{
		TenantID: tenant, Before: before, KeepTag: keepTag, Max: int32(min(limit, 1000)), //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, fmt.Errorf("conversations: expired file messages: %w", err)
	}
	out := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		out[i] = r.MessageID
	}
	return out, nil
}

// MarkFilesExpired implements app.RetentionRepository.
func (Retention) MarkFilesExpired(ctx context.Context, message uuid.UUID) error {
	q, tenant, ctx, cancel, err := querier(ctx)
	if err != nil {
		return err
	}
	defer cancel()
	if err := q.MarkFilesExpired(ctx, sqlcgen.MarkFilesExpiredParams{TenantID: tenant, ID: message}); err != nil {
		return fmt.Errorf("conversations: mark files expired: %w", err)
	}
	return nil
}
