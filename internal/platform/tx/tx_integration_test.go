//go:build integration

package tx_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/auth"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// singleConnPool opens a pool of one connection as the application user, so every
// transaction reuses the same server session.
func singleConnPool(t *testing.T, d *testdb.DB) *pgxpool.Pool {
	t.Helper()
	cfg, err := pgxpool.ParseConfig(d.AppURL)
	require.NoError(t, err)
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func setting(ctx context.Context, t *testing.T) string {
	t.Helper()
	q, err := tx.From(ctx)
	require.NoError(t, err)
	var v *string
	require.NoError(t, q.QueryRow(ctx, `SELECT current_setting('app.tenant_id', true)`).Scan(&v))
	if v == nil {
		return ""
	}
	return *v
}

func TestWithTenant_SettingLivesOnlyInItsTransaction(t *testing.T) {
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(singleConnPool(t, d), discard)
	ctxA := tenancy.WithTenantID(context.Background(), tenantA)
	ctxB := tenancy.WithTenantID(context.Background(), tenantB)

	require.NoError(t, r.WithTenant(ctxA, func(ctx context.Context) error {
		require.Equal(t, tenantA.String(), setting(ctx, t))
		return nil
	}))
	require.NoError(t, r.WithTenant(ctxB, func(ctx context.Context) error {
		require.Equal(t, tenantB.String(), setting(ctx, t))
		return nil
	}))
	require.NoError(t, r.WithoutTenant(ctxA, "test.after", func(ctx context.Context) error {
		require.Empty(t, setting(ctx, t), "the same connection no longer has a tenant")
		return nil
	}))
	// A rolled back transaction does not leave its tenant behind either.
	_ = r.WithTenant(ctxA, func(context.Context) error { return errors.New("rollback") })
	require.NoError(t, r.WithoutTenant(ctxA, "test.after_rollback", func(ctx context.Context) error {
		require.Empty(t, setting(ctx, t))
		return nil
	}))
}

func TestWithoutTenant_CommitAndRollback(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	insert := func(email string) func(context.Context) error {
		return func(ctx context.Context) error {
			q, err := tx.From(ctx)
			if err != nil {
				return err
			}
			_, err = q.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES (gen_random_uuid(), $1, 'X')`, email)
			return err
		}
	}

	require.NoError(t, r.WithoutTenant(ctx, "test.commit", insert("kept@example.com")))
	boom := errors.New("boom")
	err := r.WithoutTenant(ctx, "test.rollback", func(ctx context.Context) error {
		require.NoError(t, insert("dropped@example.com")(ctx))
		return boom
	})
	require.ErrorIs(t, err, boom)

	var emails []string
	rows, err := d.Pool.Query(ctx, `SELECT email FROM users ORDER BY email`)
	require.NoError(t, err)
	for rows.Next() {
		var e string
		require.NoError(t, rows.Scan(&e))
		emails = append(emails, e)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{"kept@example.com"}, emails)
}

func userSetting(ctx context.Context, t *testing.T) string {
	t.Helper()
	q, err := tx.From(ctx)
	require.NoError(t, err)
	var v *string
	require.NoError(t, q.QueryRow(ctx, `SELECT current_setting('app.user_id', true)`).Scan(&v))
	if v == nil {
		return ""
	}
	return *v
}

// ADR-0037: app.user_id comes from the principal and lives only in its transaction.
func TestForUser_SettingLivesOnlyInItsTransaction(t *testing.T) {
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(singleConnPool(t, d), discard)
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{UserID: userA})

	require.NoError(t, r.ForUser(ctx, "test.mine", func(ctx context.Context) error {
		require.Equal(t, userA.String(), userSetting(ctx, t))
		require.Empty(t, setting(ctx, t), "no tenant")
		return nil
	}))
	require.NoError(t, r.WithoutTenant(ctx, "test.after", func(ctx context.Context) error {
		require.Empty(t, userSetting(ctx, t), "the same connection no longer has a user")
		return nil
	}))
}
