//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

func newUser(t *testing.T, email string) domain.User {
	t.Helper()
	uid, err := id.NewV7()
	require.NoError(t, err)
	return domain.User{ID: uid, Email: email, DisplayName: "Dev"}
}

func TestUsers_GetByID(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	repo := postgres.NewUsers(d.Pool)

	created, err := repo.UpsertDevUser(ctx, newUser(t, "dev@omni.local"))
	require.NoError(t, err)

	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, got)

	_, err = repo.GetByID(ctx, uuid.New())
	require.ErrorIs(t, err, domain.ErrUserNotFound)
}

func TestUsers_UpsertDevUserIsIdempotent(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	repo := postgres.NewUsers(d.Pool)

	first, err := repo.UpsertDevUser(ctx, newUser(t, "dev@omni.local"))
	require.NoError(t, err)
	// Different id and email case: still the same row.
	second, err := repo.UpsertDevUser(ctx, newUser(t, "DEV@omni.local"))
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)
}

// 20 processes starting at once must end with exactly one dev user (spec 0001 §6).
func TestConcurrent_UpsertDevUserCreatesOneRow(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	repo := postgres.NewUsers(d.Pool)
	const n = 20

	start := make(chan struct{})
	var wg sync.WaitGroup
	ids := make(chan uuid.UUID, n)
	errs := make(chan error, n)
	for range n {
		u := newUser(t, "dev@omni.local") // each "process" brings its own new id
		wg.Go(func() {
			<-start
			got, err := repo.UpsertDevUser(ctx, u)
			errs <- err
			ids <- got.ID
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	close(ids)
	for err := range errs {
		require.NoError(t, err)
	}

	// Invariant checked in the database.
	var rows int
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email = 'dev@omni.local'`).Scan(&rows))
	require.Equal(t, 1, rows)

	var stored uuid.UUID
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT id FROM users`).Scan(&stored))
	for got := range ids {
		require.Equal(t, stored, got, "every caller sees the stored row")
	}
}
