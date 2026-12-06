//go:build integration

package jobs_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	"github.com/stretchr/testify/require"

	"github.com/Olmedo1996/omni/internal/platform/db"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

var (
	discard = slog.New(slog.NewTextHandler(io.Discard, nil))
	tenantA = uuid.MustParse("0190c8a2-0000-7000-8000-00000000000a")
)

type probeArgs struct{ N int }

func (probeArgs) Kind() string { return "test_probe" }

// migrated returns a database with goose and River migrations and the application user.
func migrated(t *testing.T) *testdb.DB {
	t.Helper()
	return testdb.NewMigrated(t)
}

func jobRows(t *testing.T, pool *pgxpool.Pool) []map[string]any {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT state::text, metadata FROM river_job WHERE kind = 'test_probe' ORDER BY id`)
	require.NoError(t, err)
	var out []map[string]any
	for rows.Next() {
		var state string
		var meta []byte
		require.NoError(t, rows.Scan(&state, &meta))
		m := map[string]any{}
		require.NoError(t, json.Unmarshal(meta, &m))
		m["_state"] = state
		out = append(out, m)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestMigrate_IdempotentAndConcurrent(t *testing.T) {
	ctx := context.Background()
	d := testdb.New(t) // River not migrated yet

	const n = 10
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for range n {
		pool, err := db.Open(ctx, d.URL) // one pool per "process"
		require.NoError(t, err)
		t.Cleanup(pool.Close)
		wg.Go(func() {
			<-start
			errs <- jobs.Migrate(ctx, pool, discard)
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.NoError(t, jobs.Migrate(ctx, d.Pool, discard), "reapplying is a no-op")

	v, err := jobs.Version(ctx, d.Pool)
	require.NoError(t, err)
	require.Positive(t, v)
}

func TestInsertTx_CommitRollbackAndTenant(t *testing.T) {
	ctx := context.Background()
	d := migrated(t)
	client, err := jobs.New(d.AppPool, jobs.Config{Logger: discard}) // insert-only
	require.NoError(t, err)
	r := tx.NewRunner(d.AppPool, discard)
	ctxA := tenancy.WithTenantID(ctx, tenantA)

	// Rollback: no job.
	boom := errors.New("boom")
	err = r.WithTenant(ctxA, func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, probeArgs{N: 1}, nil)
		require.NoError(t, err)
		return boom
	})
	require.ErrorIs(t, err, boom)
	require.Empty(t, jobRows(t, d.Pool))

	// Commit: one job carrying the tenant.
	require.NoError(t, r.WithTenant(ctxA, func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, probeArgs{N: 2}, &river.InsertOpts{Metadata: []byte(`{"origin":"test"}`)})
		return err
	}))
	got := jobRows(t, d.Pool)
	require.Len(t, got, 1)
	require.Equal(t, tenantA.String(), got[0]["tenant_id"])
	require.Equal(t, "test", got[0]["origin"], "existing metadata is kept")

	// Global transaction: no tenant even if the context has one.
	require.NoError(t, r.WithoutTenant(ctxA, "test.system_job", func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, probeArgs{N: 3}, nil)
		return err
	}))
	got = jobRows(t, d.Pool)
	require.Len(t, got, 2)
	require.NotContains(t, got[1], "tenant_id")

	// Outside a transaction: refused.
	_, err = client.InsertTx(ctxA, probeArgs{N: 4}, nil)
	require.ErrorIs(t, err, tx.ErrNoTx)
}

// completeWorker writes its effect and completes the job in the same transaction, then
// fails on purpose (rollback) on the first attempt.
type completeWorker struct {
	river.WorkerDefaults[probeArgs]
	runner   *tx.Runner
	attempts chan int
}

func (w *completeWorker) Work(ctx context.Context, job *river.Job[probeArgs]) error {
	w.attempts <- job.Attempt
	return w.runner.WithoutTenant(ctx, "test.complete", func(ctx context.Context) error {
		if _, err := jobs.CompleteTx(ctx, job); err != nil {
			return err
		}
		if job.Attempt == 1 {
			return errors.New("effect failed: roll back the completion too")
		}
		return nil
	})
}

func (w *completeWorker) NextRetry(*river.Job[probeArgs]) time.Time { return time.Now() }

func TestCompleteTx_RollbackLeavesJobToRetry(t *testing.T) {
	ctx := context.Background()
	d := migrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	w := &completeWorker{runner: r, attempts: make(chan int, 10)}
	workers := river.NewWorkers()
	river.AddWorker(workers, w)
	client, err := jobs.New(d.AppPool, jobs.Config{Logger: discard, Workers: workers, Queues: jobs.DefaultQueues()})
	require.NoError(t, err)

	require.NoError(t, r.WithoutTenant(ctx, "test.enqueue", func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, probeArgs{N: 1}, nil)
		return err
	}))
	require.NoError(t, client.Start(ctx))
	t.Cleanup(func() { _ = client.Stop(context.Background()) })

	require.Equal(t, 1, <-w.attempts)
	require.Equal(t, 2, waitAttempt(t, w.attempts), "the rolled back completion left the job to retry")
	require.Eventually(t, func() bool {
		rows := jobRows(t, d.Pool)
		return len(rows) == 1 && rows[0]["_state"] == string(rivertype.JobStateCompleted)
	}, 10*time.Second, 50*time.Millisecond)
}

func waitAttempt(t *testing.T, ch chan int) int {
	t.Helper()
	select {
	case a := <-ch:
		return a
	case <-time.After(15 * time.Second):
		t.Fatal("job was not retried")
		return 0
	}
}
