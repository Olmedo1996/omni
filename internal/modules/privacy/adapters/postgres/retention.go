package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/privacy/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var _ app.RetentionRepository = Repo{}

func toRetention(r sqlcgen.RetentionSetting) app.RetentionSettings {
	out := app.RetentionSettings{
		Version: int(r.Version), LastRunAt: r.LastRunAt, LastConversations: int(r.LastConversations), LastFiles: int(r.LastFiles),
	}
	if r.ConversationsDays.Valid {
		out.ConversationDays = int(r.ConversationsDays.Int16)
	}
	if r.FilesDays.Valid {
		out.FileDays = int(r.FilesDays.Int16)
	}
	if r.KeepTag != nil {
		out.KeepTag = *r.KeepTag
	}
	return out
}

func days(n int) pgtype.Int2 {
	if n == 0 {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: int16(n), Valid: true} //nolint:gosec // at most MaxRetentionDays
}

// Retention implements app.RetentionRepository; without a row it is off, version 0.
func (Repo) Retention(ctx context.Context) (app.RetentionSettings, error) {
	r, err := run(ctx, "get retention", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.RetentionSetting, error) {
		return q.GetRetention(ctx, t)
	})
	if errors.Is(err, errNoRow) {
		return app.RetentionSettings{}, nil
	}
	if err != nil {
		return app.RetentionSettings{}, err
	}
	return toRetention(r), nil
}

// SaveRetention implements app.RetentionRepository; ok false when the version moved.
func (Repo) SaveRetention(ctx context.Context, r domain.Retention, version int, by uuid.UUID, now time.Time) (app.RetentionSettings, bool, error) {
	var tag *string
	if r.KeepTag != "" {
		tag = &r.KeepTag
	}
	row, err := run(ctx, "save retention", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (sqlcgen.RetentionSetting, error) {
		if version == 0 {
			return q.InsertRetention(ctx, sqlcgen.InsertRetentionParams{
				TenantID: t, ConversationsDays: days(r.ConversationDays), FilesDays: days(r.FileDays), KeepTag: tag, UserID: &by, Now: now,
			})
		}
		return q.UpdateRetention(ctx, sqlcgen.UpdateRetentionParams{
			ConversationsDays: days(r.ConversationDays), FilesDays: days(r.FileDays), KeepTag: tag, UserID: &by, Now: now,
			TenantID: t, Version: int32(version), //nolint:gosec // a version is small
		})
	})
	if errors.Is(err, errNoRow) {
		return app.RetentionSettings{}, false, nil
	}
	if err != nil {
		return app.RetentionSettings{}, false, err
	}
	return toRetention(row), true, nil
}

// RecordRetentionRun implements app.RetentionRepository.
func (Repo) RecordRetentionRun(ctx context.Context, conversations, files int, now time.Time) error {
	_, err := run(ctx, "record retention run", func(ctx context.Context, q *sqlcgen.Queries, t uuid.UUID) (struct{}, error) {
		return struct{}{}, q.RecordRetentionRun(ctx, sqlcgen.RecordRetentionRunParams{
			TenantID: t, Now: &now, Conversations: int32(conversations), Files: int32(files), //nolint:gosec // bounded by the batches
		})
	})
	return err
}

// TenantIDs implements app.RetentionRepository; it runs without a company.
func (Repo) TenantIDs(ctx context.Context) ([]uuid.UUID, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	ids, err := sqlcgen.New(t).ListTenantIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("privacy: list companies: %w", err)
	}
	return ids, nil
}
