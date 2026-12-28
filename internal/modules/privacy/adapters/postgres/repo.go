// Package postgres implements the privacy persistence port with sqlc. Every method runs in the
// transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/privacy/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the privacy repository.
type Repo struct{}

var _ app.Repository = Repo{}

var errNoRow = errors.New("privacy: no row")

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (T, error)) (T, error) {
	var zero T
	t, err := tx.From(ctx)
	if err != nil {
		return zero, err
	}
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return zero, ptenancy.ErrNoTenant
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t), tenant)
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, errNoRow
	}
	return v, fmt.Errorf("privacy: %s: %w", what, err)
}

func toSettings(r sqlcgen.PrivacySetting) (app.Settings, error) {
	custom := []domain.CustomRule{}
	if err := json.Unmarshal(r.Custom, &custom); err != nil {
		return app.Settings{}, fmt.Errorf("privacy: decode rules: %w", err)
	}
	rules := r.Rules
	if rules == nil {
		rules = []string{}
	}
	return app.Settings{Builtins: rules, Custom: custom, Version: int(r.Version), UpdatedAt: r.UpdatedAt}, nil
}

// Settings implements app.Repository.
func (Repo) Settings(ctx context.Context) (app.Settings, bool, error) {
	r, err := run(ctx, "get settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacySetting, error) {
		return q.GetPrivacySettings(ctx, tenant)
	})
	if errors.Is(err, errNoRow) {
		return app.Settings{}, false, nil
	}
	if err != nil {
		return app.Settings{}, false, err
	}
	st, err := toSettings(r)
	return st, err == nil, err
}

// Save implements app.Repository.
func (Repo) Save(ctx context.Context, builtins []string, custom []domain.CustomRule, version int, by uuid.UUID, now time.Time) (app.Settings, bool, error) {
	raw, err := json.Marshal(custom)
	if err != nil {
		return app.Settings{}, false, err
	}
	r, err := run(ctx, "save settings", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacySetting, error) {
		return q.UpsertPrivacySettings(ctx, sqlcgen.UpsertPrivacySettingsParams{
			TenantID: tenant, Rules: builtins, Custom: raw, UpdatedBy: &by, Now: now, Version: int32(version), //nolint:gosec // versions are small
		})
	})
	if errors.Is(err, errNoRow) {
		return app.Settings{}, false, nil
	}
	if err != nil {
		return app.Settings{}, false, err
	}
	st, err := toSettings(r)
	return st, err == nil, err
}

var _ app.ReviewRepository = Repo{}

func toReview(r sqlcgen.PrivacyReview) app.Review {
	return app.Review{
		ID: r.ID, Status: r.Status, Stage: r.Stage, Cursor: r.CursorID, Scanned: int(r.Scanned), Changed: int(r.Changed),
		ChangedOther: int(r.ChangedOther), RequestedBy: r.RequestedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, FinishedAt: r.FinishedAt,
	}
}

// InsertReview implements app.ReviewRepository.
func (Repo) InsertReview(ctx context.Context, id, by uuid.UUID, now time.Time) (app.Review, error) {
	r, err := run(ctx, "insert review", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacyReview, error) {
		return q.InsertPrivacyReview(ctx, sqlcgen.InsertPrivacyReviewParams{ID: id, TenantID: tenant, RequestedBy: &by, Now: now})
	})
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return app.Review{}, app.ErrReviewRunning
	}
	return toReview(r), err
}

// LatestReview implements app.ReviewRepository.
func (Repo) LatestReview(ctx context.Context) (app.Review, bool, error) {
	r, err := run(ctx, "latest review", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacyReview, error) {
		return q.LatestPrivacyReview(ctx, tenant)
	})
	if errors.Is(err, errNoRow) {
		return app.Review{}, false, nil
	}
	return toReview(r), err == nil, err
}

// LockReview implements app.ReviewRepository.
func (Repo) LockReview(ctx context.Context, id uuid.UUID) (app.Review, bool, error) {
	r, err := run(ctx, "lock review", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacyReview, error) {
		return q.LockPrivacyReview(ctx, sqlcgen.LockPrivacyReviewParams{TenantID: tenant, ID: id})
	})
	if errors.Is(err, errNoRow) {
		return app.Review{}, false, nil
	}
	return toReview(r), err == nil, err
}

// AdvanceReview implements app.ReviewRepository.
func (Repo) AdvanceReview(ctx context.Context, id uuid.UUID, stage string, cursor *uuid.UUID, scanned, changed, changedOther int, now time.Time) (app.Review, error) {
	r, err := run(ctx, "advance review", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (sqlcgen.PrivacyReview, error) {
		return q.AdvancePrivacyReview(ctx, sqlcgen.AdvancePrivacyReviewParams{
			Stage: stage, CursorID: cursor, Scanned: int32(scanned), Changed: int32(changed), ChangedOther: int32(changedOther), //nolint:gosec // one batch
			Now: now, TenantID: tenant, ID: id,
		})
	})
	return toReview(r), err
}

// FailReview implements app.ReviewRepository.
func (Repo) FailReview(ctx context.Context, id uuid.UUID, now time.Time) error {
	_, err := run(ctx, "fail review", func(ctx context.Context, q *sqlcgen.Queries, tenant uuid.UUID) (struct{}, error) {
		return struct{}{}, q.FailPrivacyReview(ctx, sqlcgen.FailPrivacyReviewParams{Now: now, TenantID: tenant, ID: id})
	})
	return err
}
