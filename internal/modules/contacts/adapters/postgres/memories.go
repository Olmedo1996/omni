package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/contacts/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/contacts/domain"
)

func toMemory(r sqlcgen.ContactMemory) domain.Memory {
	return domain.Memory{
		ID: r.ID, ContactID: r.ContactID, Text: r.Text, Source: r.Source, UpdatedBy: r.UpdatedBy,
		ConversationID: r.ConversationID, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

// ListMemories implements app.MemoryRepository: oldest first.
func (Repo) ListMemories(ctx context.Context, contactID uuid.UUID) ([]domain.Memory, error) {
	rows, err := run(ctx, "list memories", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]sqlcgen.ContactMemory, error) {
		return q.ListMemories(ctx, sqlcgen.ListMemoriesParams{TenantID: tenant, ContactID: contactID})
	})
	out := make([]domain.Memory, len(rows))
	for i, r := range rows {
		out[i] = toMemory(r)
	}
	return out, err
}

// GetMemory implements app.MemoryRepository.
func (Repo) GetMemory(ctx context.Context, contactID, id uuid.UUID) (domain.Memory, error) {
	return run(ctx, "get memory", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Memory, error) {
		r, err := q.GetMemory(ctx, sqlcgen.GetMemoryParams{TenantID: tenant, ContactID: contactID, ID: id})
		return toMemory(r), err
	})
}

// InsertMemory implements app.MemoryRepository.
func (Repo) InsertMemory(ctx context.Context, m app.NewMemory) (domain.Memory, error) {
	return run(ctx, "insert memory", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Memory, error) {
		r, err := q.InsertMemory(ctx, sqlcgen.InsertMemoryParams{
			ID: m.ID, TenantID: tenant, ContactID: m.ContactID, Text: m.Text, Source: m.Source,
			UpdatedBy: m.UpdatedBy, ConversationID: m.ConversationID, Now: m.Now,
		})
		return toMemory(r), err
	})
}

// UpdateMemory implements app.MemoryRepository.
func (Repo) UpdateMemory(ctx context.Context, contactID, id uuid.UUID, version int32, text, source string, by *uuid.UUID, now time.Time) (domain.Memory, bool, error) {
	m, err := run(ctx, "update memory", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (domain.Memory, error) {
		r, err := q.UpdateMemory(ctx, sqlcgen.UpdateMemoryParams{
			Text: text, Source: source, UpdatedBy: by, Now: now, TenantID: tenant, ContactID: contactID, ID: id, ExpectedVersion: version,
		})
		return toMemory(r), err
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Memory{}, false, nil
	}
	return m, err == nil, err
}

// DeleteMemory implements app.MemoryRepository.
func (Repo) DeleteMemory(ctx context.Context, contactID, id uuid.UUID) (bool, error) {
	n, err := run(ctx, "delete memory", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.DeleteMemory(ctx, sqlcgen.DeleteMemoryParams{TenantID: tenant, ContactID: contactID, ID: id})
	})
	return n > 0, err
}

// DeleteAIMemory implements app.MemoryRepository.
func (Repo) DeleteAIMemory(ctx context.Context, contactID, id uuid.UUID, version int32) (bool, error) {
	n, err := run(ctx, "delete ai memory", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.DeleteAIMemory(ctx, sqlcgen.DeleteAIMemoryParams{TenantID: tenant, ContactID: contactID, ID: id, ExpectedVersion: version})
	})
	return n > 0, err
}

// TrimAIMemories implements app.MemoryRepository.
func (Repo) TrimAIMemories(ctx context.Context, contactID uuid.UUID, keep int) (int64, error) {
	return run(ctx, "trim ai memories", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (int64, error) {
		return q.TrimAIMemories(ctx, sqlcgen.TrimAIMemoriesParams{TenantID: tenant, ContactID: contactID, Keep: int32(keep)}) //nolint:gosec // a small constant
	})
}

// DeleteMemories implements app.MemoryRepository.
func (Repo) DeleteMemories(ctx context.Context, contactID uuid.UUID) error {
	_, err := run(ctx, "delete memories", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.DeleteMemoriesByContact(ctx, sqlcgen.DeleteMemoriesByContactParams{TenantID: tenant, ContactID: contactID})
	})
	return err
}

// MoveMemories implements app.MergeRepository.
func (Repo) MoveMemories(ctx context.Context, from, to uuid.UUID) ([]uuid.UUID, error) {
	return run(ctx, "move memories", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) ([]uuid.UUID, error) {
		return q.MoveMemories(ctx, sqlcgen.MoveMemoriesParams{TenantID: tenant, FromID: from, ToID: to})
	})
}

// MoveMemoriesBack implements app.MergeRepository.
func (Repo) MoveMemoriesBack(ctx context.Context, ids []uuid.UUID, from, to uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := run(ctx, "move memories back", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.MoveMemoriesByIDs(ctx, sqlcgen.MoveMemoriesByIDsParams{TenantID: tenant, FromID: from, ToID: to, Ids: ids})
	})
	return err
}
