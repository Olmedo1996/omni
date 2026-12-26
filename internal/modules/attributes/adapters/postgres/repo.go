// Package postgres implements the attributes persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), so row level security applies.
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

	"github.com/Olmedo1996/omni/internal/modules/attributes/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/attributes/app"
	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

const uniqueViolation = "23505"

// Repo is the attributes repository.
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
	if errors.As(err, &pg) && pg.Code == uniqueViolation && pg.ConstraintName == "attribute_definitions_key" {
		return v, domain.ErrDuplicateKey
	}
	return v, fmt.Errorf("attributes: %s: %w", what, err)
}

func toDefinition(r sqlcgen.AttributeDefinition) (domain.Definition, error) {
	var opts []domain.Option
	if err := json.Unmarshal(r.Options, &opts); err != nil {
		return domain.Definition{}, fmt.Errorf("attributes: decode options: %w", err)
	}
	return domain.Definition{
		ID: r.ID, TenantID: r.TenantID, Model: domain.Model(r.Model), Key: r.Key, Name: r.Name,
		Type: domain.Type(r.Type), Description: r.Description, Options: opts, Version: r.Version,
		RequiredToResolve: r.RequiredToResolve, ResolveInboxes: r.ResolveInboxIds,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

func toDefinitions(rows []sqlcgen.AttributeDefinition) ([]domain.Definition, error) {
	out := make([]domain.Definition, 0, len(rows))
	for _, r := range rows {
		d, err := toDefinition(r)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func encodeOptions(opts []domain.Option) ([]byte, error) {
	if opts == nil {
		opts = []domain.Option{}
	}
	return json.Marshal(opts)
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, tenant uuid.UUID, model *domain.Model) ([]domain.Definition, error) {
	var m *string
	if model != nil {
		s := string(*model)
		m = &s
	}
	rows, err := run(ctx, "list", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.AttributeDefinition, error) {
		return q.ListDefinitions(ctx, sqlcgen.ListDefinitionsParams{TenantID: tenant, Model: m})
	})
	if err != nil {
		return nil, err
	}
	return toDefinitions(rows)
}

// OfModelForShare implements app.Repository.
func (Repo) OfModelForShare(ctx context.Context, tenant uuid.UUID, model domain.Model) ([]domain.Definition, error) {
	rows, err := run(ctx, "definitions for share", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.AttributeDefinition, error) {
		return q.DefinitionsOfModelForShare(ctx, sqlcgen.DefinitionsOfModelForShareParams{TenantID: tenant, Model: string(model)})
	})
	if err != nil {
		return nil, err
	}
	return toDefinitions(rows)
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Definition, error) {
	r, err := run(ctx, "get", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.AttributeDefinition, error) {
		return q.GetDefinition(ctx, sqlcgen.GetDefinitionParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.Definition{}, err
	}
	return toDefinition(r)
}

// GetForUpdate implements app.Repository.
func (Repo) GetForUpdate(ctx context.Context, tenant, id uuid.UUID) (domain.Definition, error) {
	r, err := run(ctx, "get for update", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.AttributeDefinition, error) {
		return q.GetDefinitionForUpdate(ctx, sqlcgen.GetDefinitionForUpdateParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.Definition{}, err
	}
	return toDefinition(r)
}

// Count implements app.Repository.
func (Repo) Count(ctx context.Context, tenant uuid.UUID, model domain.Model) (int, error) {
	n, err := run(ctx, "count", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.CountDefinitions(ctx, sqlcgen.CountDefinitionsParams{TenantID: tenant, Model: string(model)})
	})
	return int(n), err
}

// ExistsKey implements app.Repository.
func (Repo) ExistsKey(ctx context.Context, tenant uuid.UUID, model domain.Model, key string) (bool, error) {
	return run(ctx, "exists key", func(ctx context.Context, q *sqlcgen.Queries) (bool, error) {
		return q.ExistsKey(ctx, sqlcgen.ExistsKeyParams{TenantID: tenant, Model: string(model), Key: key})
	})
}

// Insert implements app.Repository. No row means the key is taken (ON CONFLICT DO NOTHING).
func (Repo) Insert(ctx context.Context, d domain.Definition, now time.Time) (domain.Definition, error) {
	opts, err := encodeOptions(d.Options)
	if err != nil {
		return domain.Definition{}, err
	}
	r, err := run(ctx, "insert", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.AttributeDefinition, error) {
		return q.InsertDefinition(ctx, sqlcgen.InsertDefinitionParams{
			ID: d.ID, TenantID: d.TenantID, Model: string(d.Model), Key: d.Key, Name: d.Name,
			Type: string(d.Type), Description: d.Description, Options: opts, Now: now,
			RequiredToResolve: d.RequiredToResolve, ResolveInboxIds: inboxIDs(d.ResolveInboxes),
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Definition{}, domain.ErrDuplicateKey
	}
	if err != nil {
		return domain.Definition{}, err
	}
	return toDefinition(r)
}

// Update implements app.Repository. No row means another version: the caller already locked
// the row in this transaction.
func (Repo) Update(ctx context.Context, d domain.Definition, version int32, now time.Time) (domain.Definition, error) {
	opts, err := encodeOptions(d.Options)
	if err != nil {
		return domain.Definition{}, err
	}
	r, err := run(ctx, "update", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.AttributeDefinition, error) {
		return q.UpdateDefinition(ctx, sqlcgen.UpdateDefinitionParams{
			Name: d.Name, Description: d.Description, Options: opts, Now: now,
			RequiredToResolve: d.RequiredToResolve, ResolveInboxIds: inboxIDs(d.ResolveInboxes),
			TenantID: d.TenantID, ID: d.ID, Version: version,
		})
	})
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Definition{}, domain.ErrVersionConflict
	}
	if err != nil {
		return domain.Definition{}, err
	}
	return toDefinition(r)
}

// Delete implements app.Repository.
func (Repo) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	n, err := run(ctx, "delete", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DeleteDefinition(ctx, sqlcgen.DeleteDefinitionParams{TenantID: tenant, ID: id})
	})
	if err == nil && n == 0 {
		err = domain.ErrNotFound
	}
	return err
}

// inboxIDs never sends NULL: the column is NOT NULL with an empty array for every inbox.
func inboxIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
