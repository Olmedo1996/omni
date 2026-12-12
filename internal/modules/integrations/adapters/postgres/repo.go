// Package postgres implements the integrations persistence port with sqlc. Every method
// runs in the transaction of the context (tx.From), so row level security applies.
package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Olmedo1996/omni/internal/modules/integrations/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/modules/integrations/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds every query so a dead database answers fast.
const QueryTimeout = 2 * time.Second

// Repo is the connections repository.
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
	return v, fmt.Errorf("integrations: %s: %w", what, err)
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, c app.NewConnection) (bool, error) {
	cfg, err := json.Marshal(c.Config)
	if err != nil {
		return false, errors.New("integrations: cannot encode config")
	}
	by := c.CreatedBy
	n, err := run(ctx, "insert connection", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.InsertConnection(ctx, sqlcgen.InsertConnectionParams{
			ID: c.ID, TenantID: c.TenantID, Provider: c.Provider, ExternalID: c.ExternalID, Config: cfg,
			CredentialsEnc: c.CredentialsEnc, WebhookTokenEnc: c.WebhookTokenEnc, WebhookTokenHash: c.WebhookTokenHash,
			KeyID: pgtype.Int2{Int16: c.KeyID, Valid: true}, Now: c.Now, CreatedBy: &by,
		})
	})
	return n == 1, err
}

func toDomain(r sqlcgen.GetConnectionRow) (domain.Connection, error) {
	cfg := map[string]string{}
	if err := json.Unmarshal(r.Config, &cfg); err != nil {
		return domain.Connection{}, errors.New("integrations: corrupt config")
	}
	return domain.Connection{
		ID: r.ID, TenantID: r.TenantID, Provider: r.Provider, ExternalID: r.ExternalID,
		Status: domain.Status(r.Status), Config: cfg, CredentialsSet: r.CredentialsSet,
		ConnectedAt: r.ConnectedAt, DisconnectedAt: r.DisconnectedAt, CreatedAt: r.CreatedAt,
	}, nil
}

// Get implements app.Repository.
func (Repo) Get(ctx context.Context, tenant, id uuid.UUID) (domain.Connection, error) {
	r, err := run(ctx, "get connection", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetConnectionRow, error) {
		return q.GetConnection(ctx, sqlcgen.GetConnectionParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return domain.Connection{}, err
	}
	return toDomain(r)
}

// Sealed implements app.Repository.
func (Repo) Sealed(ctx context.Context, tenant, id uuid.UUID) (app.Sealed, error) {
	r, err := run(ctx, "get connection secrets", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetConnectionSecretsRow, error) {
		return q.GetConnectionSecrets(ctx, sqlcgen.GetConnectionSecretsParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return app.Sealed{}, err
	}
	return app.Sealed{CredentialsEnc: r.CredentialsEnc, WebhookTokenEnc: r.WebhookTokenEnc, KeyID: r.KeyID.Int16}, nil
}

// ActiveByAccount implements app.Repository.
func (Repo) ActiveByAccount(ctx context.Context, tenant uuid.UUID, provider, externalID string) (uuid.UUID, error) {
	return run(ctx, "get active by account", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.GetActiveByAccount(ctx, sqlcgen.GetActiveByAccountParams{TenantID: tenant, Provider: provider, ExternalID: externalID})
	})
}
