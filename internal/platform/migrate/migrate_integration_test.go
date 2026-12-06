//go:build integration

package migrate_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/migrate"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func tableExists(t *testing.T, d *testdb.DB, name string) bool {
	t.Helper()
	var ok bool
	err := d.Pool.QueryRow(context.Background(), "SELECT to_regclass($1) IS NOT NULL", name).Scan(&ok)
	require.NoError(t, err)
	return ok
}

func roleExists(t *testing.T, d *testdb.DB, name string) bool {
	t.Helper()
	var ok bool
	err := d.Pool.QueryRow(context.Background(), "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", name).Scan(&ok)
	require.NoError(t, err)
	return ok
}

func TestUp_DownUp(t *testing.T) {
	ctx := context.Background()
	d := testdb.New(t)

	require.NoError(t, migrate.Up(ctx, d.Pool, discard))
	require.True(t, tableExists(t, d, "users"))
	require.True(t, roleExists(t, d, "omni_app"))

	// Reapplying is a no-op.
	require.NoError(t, migrate.Up(ctx, d.Pool, discard))

	require.NoError(t, migrate.DownTo(ctx, d.Pool, 0))
	require.False(t, tableExists(t, d, "users"))
	require.False(t, roleExists(t, d, "omni_app"))

	require.NoError(t, migrate.Up(ctx, d.Pool, discard))
	require.True(t, tableExists(t, d, "users"))
}

func TestUsers_EmailUniqueIgnoringCase(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)

	_, err := d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES (gen_random_uuid(), 'Ana@Example.com', 'Ana')`)
	require.NoError(t, err)
	_, err = d.Pool.Exec(ctx, `INSERT INTO users (id, email, display_name) VALUES (gen_random_uuid(), 'ana@example.COM', 'Ana 2')`)
	require.ErrorContains(t, err, "users_email_key")
}

// Several processes running `migrate` at once must apply each migration exactly once.
func TestConcurrent_MigratorsApplyOnce(t *testing.T) {
	ctx := context.Background()
	d := testdb.New(t)
	const n = 20

	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		pool, err := db.Open(ctx, d.URL) // one pool per "process"
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		wg.Go(func() {
			<-start
			errs <- migrate.Up(ctx, pool, discard)
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}

	var applied int
	err := d.Pool.QueryRow(ctx,
		`SELECT count(*) FROM goose_db_version WHERE version_id = 20261205120000 AND is_applied`).Scan(&applied)
	require.NoError(t, err)
	require.Equal(t, 1, applied)
}
