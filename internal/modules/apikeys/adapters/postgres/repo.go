// Package postgres implements the API keys persistence port with sqlc. Every method runs in
// the transaction of the context (tx.From), under the company of the context (RLS).
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Olmedo1996/omni/internal/modules/apikeys/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/app"
	"github.com/Olmedo1996/omni/internal/modules/apikeys/domain"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// QueryTimeout bounds each query.
const QueryTimeout = 5 * time.Second

const uniqueViolation = "23505"

// Repo is the API keys repository.
type Repo struct{}

var _ app.Repository = Repo{}

func q(ctx context.Context) (context.Context, context.CancelFunc, *sqlcgen.Queries, error) {
	t, err := tx.From(ctx)
	if err != nil {
		return ctx, func() {}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	return ctx, cancel, sqlcgen.New(t), nil
}

func toKey(r sqlcgen.ApiKey) domain.Key {
	return domain.Key{
		ID: r.ID, TenantID: r.TenantID, UserID: r.UserID, Name: r.Name, Hint: r.Hint, ReadOnly: r.ReadOnly,
		ExpiresAt: r.ExpiresAt, CreatedBy: r.CreatedBy, CreatedAt: r.CreatedAt, LastUsedAt: r.LastUsedAt, RevokedAt: r.RevokedAt,
	}
}

// Insert implements app.Repository.
func (Repo) Insert(ctx context.Context, k domain.Key, hash []byte) (domain.Key, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Key{}, err
	}
	r, err := qs.InsertKey(ctx, sqlcgen.InsertKeyParams{
		ID: k.ID, TenantID: k.TenantID, UserID: k.UserID, Name: k.Name, SecretHash: hash, Hint: k.Hint,
		ReadOnly: k.ReadOnly, ExpiresAt: k.ExpiresAt, CreatedBy: k.CreatedBy, Now: k.CreatedAt,
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == uniqueViolation && pe.ConstraintName == "api_keys_active_name" {
		return domain.Key{}, domain.ErrNameTaken
	}
	if err != nil {
		return domain.Key{}, err
	}
	return toKey(r), nil
}

// List implements app.Repository.
func (Repo) List(ctx context.Context, since time.Time) ([]domain.Key, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	rows, err := qs.ListKeys(ctx, &since)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Key, len(rows))
	for i, r := range rows {
		out[i] = toKey(r)
	}
	return out, nil
}

// CountActive implements app.Repository.
func (Repo) CountActive(ctx context.Context, now time.Time) (int, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return 0, err
	}
	n, err := qs.CountActive(ctx, &now)
	return int(n), err
}

// ByHash implements app.Repository.
func (Repo) ByHash(ctx context.Context, hash []byte) (domain.Key, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Key{}, err
	}
	r, err := qs.KeyByHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Key{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Key{}, err
	}
	return toKey(r), nil
}

// ByID implements app.Repository.
func (Repo) ByID(ctx context.Context, id uuid.UUID) (domain.Key, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return domain.Key{}, err
	}
	r, err := qs.KeyByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Key{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Key{}, err
	}
	return toKey(r), nil
}

// Revoke implements app.Repository.
func (Repo) Revoke(ctx context.Context, id, by uuid.UUID, now time.Time) (bool, error) {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return false, err
	}
	_, err = qs.RevokeKey(ctx, sqlcgen.RevokeKeyParams{ID: id, By: &by, Now: &now})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Touch implements app.Repository.
func (Repo) Touch(ctx context.Context, id uuid.UUID, now time.Time) error {
	ctx, cancel, qs, err := q(ctx)
	defer cancel()
	if err != nil {
		return err
	}
	cutoff := now.Add(-time.Minute)
	return qs.TouchKey(ctx, sqlcgen.TouchKeyParams{ID: id, Now: &now, Cutoff: &cutoff})
}
