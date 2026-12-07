//go:build integration

package postgres_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/modules/identity/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/identity/domain"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

func devUser(email string) domain.User {
	return domain.User{ID: id.New(), Email: email, DisplayName: "Dev"}
}

func upsert(t *testing.T, r *tx.Runner, u domain.User) (domain.User, error) {
	t.Helper()
	var got domain.User
	err := r.WithoutTenant(context.Background(), "test", func(ctx context.Context) error {
		var err error
		got, err = postgres.Users{}.UpsertDevUser(ctx, u, t0)
		return err
	})
	return got, err
}

func TestUsers_UpsertDevUserIsIdempotentAndVerified(t *testing.T) {
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, slog.New(slog.NewTextHandler(io.Discard, nil)))

	first, err := upsert(t, r, devUser("dev@omni.local"))
	require.NoError(t, err)
	require.True(t, first.EmailVerified)
	// Different id and email case: still the same row.
	second, err := upsert(t, r, devUser("DEV@omni.local"))
	require.NoError(t, err)
	require.Equal(t, first.ID, second.ID)

	err = r.WithoutTenant(context.Background(), "test", func(ctx context.Context) error {
		got, err := postgres.Users{}.GetByID(ctx, first.ID)
		require.Equal(t, first, got)
		return err
	})
	require.NoError(t, err)
}

func TestRepos_NeedATransaction(t *testing.T) {
	_, err := postgres.Users{}.GetByID(context.Background(), uuid.New())
	require.ErrorIs(t, err, tx.ErrNoTx)
}

// 20 processes starting at once must end with exactly one dev user (spec 0001 §6).
func TestConcurrent_UpsertDevUserCreatesOneRow(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	const n = 20

	start := make(chan struct{})
	var wg sync.WaitGroup
	ids := make(chan uuid.UUID, n)
	errs := make(chan error, n)
	for range n {
		u := devUser("dev@omni.local") // each "process" brings its own new id
		wg.Go(func() {
			<-start
			got, err := upsert(t, r, u)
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

	var rows int
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE email = 'dev@omni.local'`).Scan(&rows))
	require.Equal(t, 1, rows)

	var stored uuid.UUID
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT id FROM users`).Scan(&stored))
	for got := range ids {
		require.Equal(t, stored, got, "every caller sees the stored row")
	}
}
