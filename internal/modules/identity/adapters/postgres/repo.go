// Package postgres implements the identity persistence ports with sqlc.
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres/sqlcgen"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
)

// QueryTimeout bounds every query so a dead database answers fast (spec 0001 §4).
const QueryTimeout = 2 * time.Second

// Users is the users repository.
type Users struct {
	q *sqlcgen.Queries
}

// NewUsers returns a repository over the pool.
func NewUsers(pool *pgxpool.Pool) *Users {
	return &Users{q: sqlcgen.New(pool)}
}

// GetByID returns the user or domain.ErrUserNotFound.
func (r *Users) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	row, err := r.q.GetUserByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.ErrUserNotFound
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("identity: get user: %w", err)
	}
	return domain.User{ID: row.ID, Email: row.Email, DisplayName: row.DisplayName}, nil
}

// UpsertDevUser creates the development user or returns the existing one with the same
// email, in one statement, so concurrent callers always end with a single row.
//
// ONLY for the development user: real sign-up (spec 0003) must not reuse it, because it
// would silently link to an existing account.
func (r *Users) UpsertDevUser(ctx context.Context, u domain.User) (domain.User, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeout)
	defer cancel()
	row, err := r.q.UpsertDevUser(ctx, sqlcgen.UpsertDevUserParams{
		ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, Now: time.Now().UTC(),
	})
	if err != nil {
		return domain.User{}, fmt.Errorf("identity: upsert dev user: %w", err)
	}
	return domain.User{ID: row.ID, Email: row.Email, DisplayName: row.DisplayName}, nil
}
