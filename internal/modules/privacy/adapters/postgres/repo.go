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
