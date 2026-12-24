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
	"github.com/jackc/pgx/v5/pgconn"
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
		CredentialsState: domain.CredentialsState(r.CredentialsState), CredentialsVersion: r.CredentialsVersion,
		Webhook: webhookState(r.WebhookState, r.WebhookStateCode, r.WebhookStateAt),
	}, nil
}

// webhookState is the last registration of the webhook at the provider (spec 0021).
func webhookState(state, code *string, at *time.Time) domain.WebhookRegistration {
	if state == nil || at == nil {
		return domain.WebhookRegistration{State: domain.WebhookPending}
	}
	w := domain.WebhookRegistration{State: domain.WebhookState(*state), At: at}
	if code != nil {
		w.Code = *code
	}
	return w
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
	return app.Sealed{
		CredentialsEnc: r.CredentialsEnc, WebhookTokenEnc: r.WebhookTokenEnc, KeyID: r.KeyID.Int16,
		State: domain.CredentialsState(r.CredentialsState), Version: r.CredentialsVersion,
	}, nil
}

// LockSealed implements app.Repository.
func (Repo) LockSealed(ctx context.Context, tenant, id uuid.UUID) (app.Sealed, error) {
	r, err := run(ctx, "lock connection secrets", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.LockConnectionSecretsRow, error) {
		return q.LockConnectionSecrets(ctx, sqlcgen.LockConnectionSecretsParams{TenantID: tenant, ID: id})
	})
	if err != nil {
		return app.Sealed{}, err
	}
	return app.Sealed{
		CredentialsEnc: r.CredentialsEnc, WebhookTokenEnc: r.WebhookTokenEnc, KeyID: r.KeyID.Int16,
		State: domain.CredentialsState(r.CredentialsState), Version: r.CredentialsVersion,
	}, nil
}

// RenewCredentials implements app.Repository.
func (Repo) RenewCredentials(ctx context.Context, tenant, id uuid.UUID, version int32, enc []byte, keyID int16, now time.Time) (bool, error) {
	n, err := run(ctx, "renew credentials", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.RenewCredentials(ctx, sqlcgen.RenewCredentialsParams{
			TenantID: tenant, ID: id, Version: version, CredentialsEnc: enc,
			KeyID: pgtype.Int2{Int16: keyID, Valid: true}, Now: now,
		})
	})
	return n == 1, err
}

// ActiveByAccount implements app.Repository.
func (Repo) ActiveByAccount(ctx context.Context, tenant uuid.UUID, provider, externalID string) (uuid.UUID, error) {
	return run(ctx, "get active by account", func(ctx context.Context, q *sqlcgen.Queries) (uuid.UUID, error) {
		return q.GetActiveByAccount(ctx, sqlcgen.GetActiveByAccountParams{TenantID: tenant, Provider: provider, ExternalID: externalID})
	})
}

// ActiveByWebhookHash implements app.Repository.
func (Repo) ActiveByWebhookHash(ctx context.Context, tenant uuid.UUID, hash []byte, now time.Time) (domain.Connection, error) {
	r, err := run(ctx, "get by webhook hash", func(ctx context.Context, q *sqlcgen.Queries) (sqlcgen.GetActiveByWebhookHashRow, error) {
		return q.GetActiveByWebhookHash(ctx, sqlcgen.GetActiveByWebhookHashParams{TenantID: tenant, Hash: hash, Now: now})
	})
	if err != nil {
		return domain.Connection{}, err
	}
	return domain.Connection{ID: r.ID, TenantID: r.TenantID, Provider: r.Provider, ExternalID: r.ExternalID,
		Status: domain.Status(r.Status), CredentialsSet: true,
		ViaPreviousToken: r.ViaPrevious, HasPreviousToken: r.HasPrevious}, nil
}

// Disconnect implements app.Repository.
func (Repo) Disconnect(ctx context.Context, tenant, id uuid.UUID, now time.Time) (bool, error) {
	n, err := run(ctx, "disconnect", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.DisconnectConnection(ctx, sqlcgen.DisconnectConnectionParams{TenantID: tenant, ID: id, Now: now})
	})
	return n == 1, err
}

// activeAccountIndex is the partial unique index of one active connection per account.
const activeAccountIndex = "channel_connections_active_account"

// Reactivate implements app.Repository. An UPDATE has no ON CONFLICT, and a unique
// violation aborts the whole transaction, so the UPDATE runs inside a SAVEPOINT (in pgx,
// Begin on an open transaction creates one): on a conflict only the savepoint is rolled
// back and the transaction stays usable for the caller to read who holds the account.
func (Repo) Reactivate(ctx context.Context, r app.Reactivation) (bool, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return false, err
	}
	cfg, err := json.Marshal(r.Config)
	if err != nil {
		return false, errors.New("integrations: cannot encode config")
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	sp, err := t.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("integrations: reactivate: savepoint: %w", err)
	}
	n, err := sqlcgen.New(sp).ReactivateConnection(ctx, sqlcgen.ReactivateConnectionParams{
		TenantID: r.TenantID, ID: r.ID, Config: cfg, CredentialsEnc: r.CredentialsEnc,
		WebhookTokenEnc: r.WebhookTokenEnc, WebhookTokenHash: r.WebhookTokenHash,
		KeyID: pgtype.Int2{Int16: r.KeyID, Valid: true}, Now: r.Now,
	})
	if err != nil {
		_ = sp.Rollback(ctx) // back to the savepoint
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == activeAccountIndex {
			return false, domain.ErrAccountInUse
		}
		return false, fmt.Errorf("integrations: reactivate: %w", err)
	}
	if err := sp.Commit(ctx); err != nil { // releases the savepoint
		return false, fmt.Errorf("integrations: reactivate: release: %w", err)
	}
	return n == 1, nil
}

// ListByIDs implements app.Repository.
func (Repo) ListByIDs(ctx context.Context, tenant uuid.UUID, ids []uuid.UUID) ([]domain.Connection, error) {
	rows, err := run(ctx, "list connections", func(ctx context.Context, q *sqlcgen.Queries) ([]sqlcgen.ListConnectionsByIDsRow, error) {
		return q.ListConnectionsByIDs(ctx, sqlcgen.ListConnectionsByIDsParams{TenantID: tenant, Ids: ids})
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Connection, 0, len(rows))
	for _, r := range rows {
		c, err := toDomain(sqlcgen.GetConnectionRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

// MarkCredentialsInvalid implements app.Repository.
func (Repo) MarkCredentialsInvalid(ctx context.Context, tenant, id uuid.UUID, version int32, now time.Time) (bool, error) {
	n, err := run(ctx, "mark credentials invalid", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.MarkCredentialsInvalid(ctx, sqlcgen.MarkCredentialsInvalidParams{TenantID: tenant, ID: id, Version: version, Now: now})
	})
	return n == 1, err
}

// ReplaceCredentials implements app.Repository.
func (Repo) ReplaceCredentials(ctx context.Context, r app.Replacement) (bool, error) {
	cfg, err := json.Marshal(r.Config)
	if err != nil {
		return false, errors.New("integrations: cannot encode config")
	}
	n, err := run(ctx, "replace credentials", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.ReplaceCredentials(ctx, sqlcgen.ReplaceCredentialsParams{
			TenantID: r.TenantID, ID: r.ID, ExternalID: r.ExternalID, Config: cfg, CredentialsEnc: r.CredentialsEnc,
			KeyID: pgtype.Int2{Int16: r.KeyID, Valid: true}, Now: r.Now,
		})
	})
	return n == 1, err
}

// SetWebhookState implements app.Repository.
func (Repo) SetWebhookState(ctx context.Context, tenant, id uuid.UUID, version int32, w domain.WebhookRegistration, now time.Time) (bool, error) {
	var code *string
	if w.Code != "" {
		code = &w.Code
	}
	n, err := run(ctx, "set webhook state", func(ctx context.Context, q *sqlcgen.Queries) (int64, error) {
		return q.SetWebhookState(ctx, sqlcgen.SetWebhookStateParams{
			TenantID: tenant, ID: id, Version: version, WebhookState: ptr(string(w.State)), WebhookStateCode: code, Now: now,
		})
	})
	return n == 1, err
}

func ptr[T any](v T) *T { return &v }
