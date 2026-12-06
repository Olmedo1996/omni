//go:build integration

package tx_test

import (
	"context"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// probeTable creates, as the owner, a tenant table with the RLS template of spec 0002 §8.
// It is not a migration: it exists only for these tests.
func probeTable(t *testing.T, d *testdb.DB) {
	t.Helper()
	_, err := d.Pool.Exec(context.Background(), `
		CREATE TABLE rls_probe (id uuid PRIMARY KEY, tenant_id uuid NOT NULL, v text NOT NULL);
		ALTER TABLE rls_probe ENABLE ROW LEVEL SECURITY;
		ALTER TABLE rls_probe FORCE ROW LEVEL SECURITY;
		CREATE POLICY tenant_isolation ON rls_probe
		  USING (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid)
		  WITH CHECK (tenant_id = NULLIF(current_setting('app.tenant_id', true), '')::uuid);`)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = d.Pool.Exec(context.Background(), `DROP TABLE IF EXISTS rls_probe`) })
}

var (
	rowA1 = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000a1")
	rowA2 = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000a2")
	rowB1 = uuid.MustParse("0190c8a2-0000-7000-8000-0000000000b1")
)

// seed inserts rows as the container superuser, which RLS does not filter.
func seed(t *testing.T, d *testdb.DB) {
	t.Helper()
	_, err := d.Pool.Exec(context.Background(),
		`INSERT INTO rls_probe (id, tenant_id, v) VALUES ($1, $4, 'a1'), ($2, $4, 'a2'), ($3, $5, 'b1')`,
		rowA1, rowA2, rowB1, tenantA, tenantB)
	require.NoError(t, err)
}

// visible returns the tenants of the rows the transaction in ctx can read.
func visible(ctx context.Context, t *testing.T) []uuid.UUID {
	t.Helper()
	q, err := tx.From(ctx)
	require.NoError(t, err)
	rows, err := q.Query(ctx, `SELECT tenant_id FROM rls_probe ORDER BY id`)
	require.NoError(t, err)
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		require.NoError(t, rows.Scan(&id))
		out = append(out, id)
	}
	require.NoError(t, rows.Err())
	return out
}

func exec(ctx context.Context, sql string, args ...any) (int64, error) {
	q, err := tx.From(ctx)
	if err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, sql, args...)
	return tag.RowsAffected(), err
}

// Acceptance criterion 1: tenant A only sees A; no tenant sees nothing; writing B's rows
// from A fails or touches nothing.
func TestRLS_IsolatesTenants(t *testing.T) {
	d := testdb.NewMigrated(t)
	probeTable(t, d)
	seed(t, d)
	r := tx.NewRunner(d.AppPool, discard)
	ctxA := tenancy.WithTenantID(context.Background(), tenantA)

	t.Run("tenant A reads only A", func(t *testing.T) {
		require.NoError(t, r.WithTenant(ctxA, func(ctx context.Context) error {
			require.Equal(t, []uuid.UUID{tenantA, tenantA}, visible(ctx, t))
			return nil
		}))
	})

	t.Run("no tenant reads nothing and cannot insert", func(t *testing.T) {
		err := r.WithoutTenant(context.Background(), "test.rls", func(ctx context.Context) error {
			require.Empty(t, visible(ctx, t))
			_, err := exec(ctx, `INSERT INTO rls_probe (id, tenant_id, v) VALUES ($1, $2, 'x')`, uuid.New(), tenantA)
			return err
		})
		requirePGCode(t, err, "42501")
	})

	t.Run("A cannot update or delete B", func(t *testing.T) {
		require.NoError(t, r.WithTenant(ctxA, func(ctx context.Context) error {
			n, err := exec(ctx, `UPDATE rls_probe SET v = 'hacked' WHERE id = $1`, rowB1)
			require.NoError(t, err)
			require.Zero(t, n)
			n, err = exec(ctx, `DELETE FROM rls_probe WHERE id = $1`, rowB1)
			require.NoError(t, err)
			require.Zero(t, n)
			return nil
		}))
		var v string
		require.NoError(t, d.Pool.QueryRow(context.Background(), `SELECT v FROM rls_probe WHERE id = $1`, rowB1).Scan(&v))
		require.Equal(t, "b1", v)
	})

	t.Run("A cannot insert a row of B", func(t *testing.T) {
		err := r.WithTenant(ctxA, func(ctx context.Context) error {
			_, err := exec(ctx, `INSERT INTO rls_probe (id, tenant_id, v) VALUES ($1, $2, 'x')`, uuid.New(), tenantB)
			return err
		})
		requirePGCode(t, err, "42501")
	})

	t.Run("A cannot move its row to B", func(t *testing.T) {
		err := r.WithTenant(ctxA, func(ctx context.Context) error {
			_, err := exec(ctx, `UPDATE rls_probe SET tenant_id = $1 WHERE id = $2`, tenantB, rowA1)
			return err
		})
		requirePGCode(t, err, "42501")
	})

	t.Run("A inserts its own rows", func(t *testing.T) {
		require.NoError(t, r.WithTenant(ctxA, func(ctx context.Context) error {
			n, err := exec(ctx, `INSERT INTO rls_probe (id, tenant_id, v) VALUES ($1, $2, 'a3')`, uuid.New(), tenantA)
			require.Equal(t, int64(1), n)
			return err
		}))
	})
}

// §6: with one pooled connection, A, then B, then no tenant each see only their rows.
func TestRLS_NoLeakAcrossPooledConnection(t *testing.T) {
	d := testdb.NewMigrated(t)
	probeTable(t, d)
	seed(t, d)
	r := tx.NewRunner(singleConnPool(t, d), discard)

	require.NoError(t, r.WithTenant(tenancy.WithTenantID(context.Background(), tenantA), func(ctx context.Context) error {
		require.Equal(t, []uuid.UUID{tenantA, tenantA}, visible(ctx, t))
		return nil
	}))
	require.NoError(t, r.WithTenant(tenancy.WithTenantID(context.Background(), tenantB), func(ctx context.Context) error {
		require.Equal(t, []uuid.UUID{tenantB}, visible(ctx, t))
		return nil
	}))
	require.NoError(t, r.WithoutTenant(context.Background(), "test.rls", func(ctx context.Context) error {
		require.Empty(t, visible(ctx, t))
		return nil
	}))
}

// Many concurrent transactions of two tenants over a small pool: none ever sees a row of
// the other tenant, whatever connection it gets.
func TestConcurrent_RLSNoCrossTenantReads(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	probeTable(t, d)
	seed(t, d)
	cfg, err := pgxpool.ParseConfig(d.AppURL)
	require.NoError(t, err)
	cfg.MaxConns = 3
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	r := tx.NewRunner(pool, discard)

	const n, rounds = 30, 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, n*rounds)
	leaks := make(chan uuid.UUID, n*rounds*3)
	for i := range n {
		tenant := tenantA
		if i%2 == 1 {
			tenant = tenantB
		}
		wg.Go(func() {
			<-start
			for range rounds {
				errs <- r.WithTenant(tenancy.WithTenantID(ctx, tenant), func(ctx context.Context) error {
					q, err := tx.From(ctx)
					if err != nil {
						return err
					}
					rows, err := q.Query(ctx, `SELECT tenant_id FROM rls_probe`)
					if err != nil {
						return err
					}
					defer rows.Close()
					for rows.Next() {
						var got uuid.UUID
						if err := rows.Scan(&got); err != nil {
							return err
						}
						if got != tenant {
							leaks <- got
						}
					}
					return rows.Err()
				})
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	close(leaks)
	for err := range errs {
		require.NoError(t, err)
	}
	require.Empty(t, leaks, "a transaction saw a row of another tenant")
}
