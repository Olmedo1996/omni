package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Olmedo1996/omni/internal/modules/ai/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/ai/app"
	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
)

// Spec 0054: what the AI read from the files of a conversation.

var _ app.ReadingRepository = Repo{}

func toReading(r sqlcgen.GetReadingRow) domain.Reading {
	out := domain.Reading{
		ID: r.ID, AttachmentID: r.AttachmentID, ConversationID: r.ConversationID, Kind: domain.ReadingKind(r.Kind),
		Status: domain.ReadingStatus(r.Status), Text: r.Text, Language: r.Language, Seconds: int(r.Seconds),
		ModelID: r.ModelID, Attempt: int(r.Attempt), RequestedBy: r.RequestedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.Reason != nil {
		out.Reason = *r.Reason
	}
	return out
}

// QueueReading implements app.ReadingRepository.
func (Repo) QueueReading(ctx context.Context, tenant uuid.UUID, r domain.Reading, now time.Time) (uuid.UUID, bool, error) {
	id, err := run(ctx, "queue reading", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.QueueReading(ctx, sqlcgen.QueueReadingParams{
			ID: r.ID, TenantID: tenant, AttachmentID: r.AttachmentID, ConversationID: r.ConversationID,
			Kind: string(r.Kind), RequestedBy: r.RequestedBy, Now: now,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return uuid.Nil, false, nil
	}
	return id, err == nil, err
}

// GetReading implements app.ReadingRepository.
func (Repo) GetReading(ctx context.Context, tenant, attachment uuid.UUID, kind domain.ReadingKind) (domain.Reading, error) {
	return run(ctx, "get reading", func(ctx context.Context, q *sqlcgen.Queries) (domain.Reading, error) {
		r, err := q.GetReading(ctx, sqlcgen.GetReadingParams{TenantID: tenant, AttachmentID: attachment, Kind: string(kind)})
		if err != nil {
			return domain.Reading{}, err
		}
		return toReading(r), nil
	})
}

// ClaimReading implements app.ReadingRepository.
func (Repo) ClaimReading(ctx context.Context, tenant, id uuid.UUID, now time.Time) (domain.Reading, bool, error) {
	r, err := run(ctx, "claim reading", func(ctx context.Context, q *sqlcgen.Queries) (domain.Reading, error) {
		r, err := q.ClaimReading(ctx, sqlcgen.ClaimReadingParams{Now: now, TenantID: tenant, ID: id, Stale: now.Add(-domain.ReadingStaleAfter)})
		if err != nil {
			return domain.Reading{}, err
		}
		return toReading(sqlcgen.GetReadingRow(r)), nil
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Reading{}, false, nil
	}
	return r, err == nil, err
}

// FinishReading implements app.ReadingRepository.
func (Repo) FinishReading(ctx context.Context, tenant uuid.UUID, r domain.Reading, now time.Time) (bool, error) {
	var reason *string
	if r.Reason != "" {
		reason = &r.Reason
	}
	n, err := run(ctx, "finish reading", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.FinishReading(ctx, sqlcgen.FinishReadingParams{
			Status: string(r.Status), Reason: reason, Text: r.Text, Language: truncate(r.Language, 20),
			Seconds: clampInt32(r.Seconds), ModelID: r.ModelID, Now: now, TenantID: tenant, ID: r.ID, Attempt: int16(r.Attempt), //nolint:gosec // at most domain.ReadingAttempts
		})
	})
	return n > 0, err
}

// RetryReading implements app.ReadingRepository.
func (Repo) RetryReading(ctx context.Context, tenant, id uuid.UUID, attempt int, now time.Time) error {
	_, err := run(ctx, "retry reading", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RetryReading(ctx, sqlcgen.RetryReadingParams{Now: now, TenantID: tenant, ID: id, Attempt: int16(attempt)}) //nolint:gosec // at most domain.ReadingAttempts
	})
	return err
}

// ConversationReadings implements app.ReadingRepository.
func (Repo) ConversationReadings(ctx context.Context, tenant, conversation uuid.UUID) ([]domain.Reading, error) {
	return run(ctx, "list readings", func(ctx context.Context, q *sqlcgen.Queries) ([]domain.Reading, error) {
		rows, err := q.ListConversationReadings(ctx, sqlcgen.ListConversationReadingsParams{TenantID: tenant, ConversationID: conversation})
		if err != nil {
			return nil, err
		}
		out := make([]domain.Reading, len(rows))
		for i, r := range rows {
			out[i] = toReading(sqlcgen.GetReadingRow(r))
		}
		return out, nil
	})
}

// truncate keeps at most n characters of s.
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

var _ app.ReadingReview = Repo{}

// ReviewReadings implements app.ReadingReview.
func (Repo) ReviewReadings(ctx context.Context, tenant uuid.UUID, after *uuid.UUID, limit int) ([]app.StoredReading, error) {
	rows, err := run(ctx, "review readings", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ReviewReadingsRow, error) {
		return q.ReviewReadings(ctx, sqlcgen.ReviewReadingsParams{TenantID: tenant, After: after, MaxRows: int32(min(limit, 10000))}) //nolint:gosec // bounded above
	})
	if err != nil {
		return nil, err
	}
	out := make([]app.StoredReading, len(rows))
	for i, r := range rows {
		out[i] = app.StoredReading{ID: r.ID, Text: r.Text}
	}
	return out, nil
}

// SetReviewedReading implements app.ReadingReview.
func (Repo) SetReviewedReading(ctx context.Context, tenant, id uuid.UUID, text string) error {
	_, err := run(ctx, "set reviewed reading", func(ctx context.Context, q *sqlcgen.Queries) (struct{}, error) {
		return struct{}{}, q.SetReviewedReading(ctx, sqlcgen.SetReviewedReadingParams{Text: text, TenantID: tenant, ID: id})
	})
	return err
}
