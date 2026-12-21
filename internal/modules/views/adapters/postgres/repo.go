// Package postgres implements the views persistence port with sqlc. Every method runs in the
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

	"github.com/Olmedo1996/omni/internal/modules/views/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/views/app"
	"github.com/Olmedo1996/omni/internal/modules/views/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the views repository.
type Repo struct{}

var _ app.Repository = Repo{}

func run[T any](ctx context.Context, what string, fn func(ctx context.Context, q *sqlcgen.Queries) (T, error)) (T, error) {
	t, err := tx.From(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	v, err := fn(ctx, sqlcgen.New(t))
	switch {
	case err == nil:
		return v, nil
	case errors.Is(err, pgx.ErrNoRows):
		return v, domain.ErrNotFound
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return v, domain.ErrNameTaken
	}
	return v, fmt.Errorf("views: %s: %w", what, err)
}

func toView(r sqlcgen.SavedView) (domain.View, error) {
	var f domain.Filter
	if err := json.Unmarshal(r.Filter, &f); err != nil {
		return domain.View{}, fmt.Errorf("views: decode filter: %w", err)
	}
	return domain.View{
		ID: r.ID, TenantID: r.TenantID, OwnerID: r.OwnerUserID, Type: r.Type, Name: r.Name, Filter: f,
		CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, tenant, user uuid.UUID, typ string) ([]domain.View, error) {
	rows, err := run(ctx, "list", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.SavedView, error) {
		return q.ListViews(ctx, sqlcgen.ListViewsParams{TenantID: tenant, Type: typ, UserID: &user})
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.View, 0, len(rows))
	for _, r := range rows {
		v, err := toView(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// GetForUpdate implements app.Repository.
func (Repo) GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.View, error) {
	r, err := run(ctx, "get", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.SavedView, error) {
		return q.GetViewForUpdate(ctx, sqlcgen.GetViewForUpdateParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.View{}, err
	}
	return toView(r)
}

// CountPersonal implements app.Repository.
func (Repo) CountPersonal(ctx context.Context, tenant, user uuid.UUID) (int, error) {
	n, err := run(ctx, "count personal", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountPersonalViews(ctx, sqlcgen.CountPersonalViewsParams{TenantID: tenant, UserID: &user})
	})
	return int(n), err
}

// CountShared implements app.Repository.
func (Repo) CountShared(ctx context.Context, tenant uuid.UUID) (int, error) {
	n, err := run(ctx, "count shared", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountSharedViews(ctx, tenant)
	})
	return int(n), err
}

// Insert implements app.Repository. No row: the name is taken (ON CONFLICT DO NOTHING).
func (Repo) Insert(ctx context.Context, v domain.View, now time.Time) (domain.View, error) {
	r, err := run(ctx, "insert", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.SavedView, error) {
		return q.InsertView(ctx, sqlcgen.InsertViewParams{
			ID: v.ID, TenantID: v.TenantID, OwnerUserID: v.OwnerID, Type: v.Type, Name: v.Name,
			Filter: encodeFilter(v.Filter), CreatedBy: v.CreatedBy, Now: now,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.View{}, domain.ErrNameTaken
	}
	if err != nil {
		return domain.View{}, err
	}
	return toView(r)
}

// Update implements app.Repository.
func (Repo) Update(ctx context.Context, v domain.View, now time.Time) (domain.View, error) {
	r, err := run(ctx, "update", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.SavedView, error) {
		return q.UpdateView(ctx, sqlcgen.UpdateViewParams{
			Name: v.Name, Filter: encodeFilter(v.Filter), Now: now, TenantID: v.TenantID, ID: v.ID,
		})
	})
	if err != nil {
		return domain.View{}, err
	}
	return toView(r)
}

// Delete implements app.Repository.
func (Repo) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	n, err := run(ctx, "delete", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteView(ctx, sqlcgen.DeleteViewParams{TenantID: tenant, ID: id})
	})
	if err == nil && n == 0 {
		err = domain.ErrNotFound
	}
	return err
}

// encodeFilter is the stored JSON of a filter: conditions as an array, never null.
func encodeFilter(f domain.Filter) []byte {
	if f.Conditions == nil {
		f.Conditions = []domain.Condition{}
	}
	b, _ := json.Marshal(f) // strings only
	return b
}
