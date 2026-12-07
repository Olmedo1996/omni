//go:build integration

package jobs_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/testdb"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

type tenantArgs struct{}

func (tenantArgs) Kind() string { return "test_tenant" }

type seen struct {
	tenant  uuid.UUID
	ok      bool
	setting string
	err     error
}

// tenantWorker reports the tenant of its context and the app.tenant_id that
// tx.WithTenant sets with it.
type tenantWorker struct {
	river.WorkerDefaults[tenantArgs]
	runner *tx.Runner
	out    chan seen
}

func (w *tenantWorker) Work(ctx context.Context, _ *river.Job[tenantArgs]) error {
	s := seen{}
	s.tenant, s.ok = tenancy.TenantID(ctx)
	s.err = w.runner.WithTenant(ctx, func(ctx context.Context) error {
		q, err := tx.From(ctx)
		if err != nil {
			return err
		}
		return q.QueryRow(ctx, `SELECT current_setting('app.tenant_id')`).Scan(&s.setting)
	})
	w.out <- s
	return nil
}

func startWorker(t *testing.T, d *testdb.DB, w river.Worker[tenantArgs], cfg jobs.Config) *jobs.Client {
	t.Helper()
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, w)
	cfg.Logger, cfg.Workers, cfg.Queues = discard, workers, jobs.DefaultQueues()
	client, err := jobs.New(d.AppPool, cfg)
	require.NoError(t, err)
	require.NoError(t, client.Start(context.Background()))
	t.Cleanup(func() { _ = client.Stop(context.Background()) })
	return client
}

// Acceptance criterion 5: the worker receives the tenant of the job and can open
// tx.WithTenant with it. The work span links to the span that enqueued the job.
func TestWorker_GetsTenantAndTraceOfEnqueuer(t *testing.T) {
	spans := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	w := &tenantWorker{runner: r, out: make(chan seen, 1)}
	client := startWorker(t, d, w, jobs.Config{})

	ctx, enqueue := otel.Tracer("test").Start(tenancy.WithTenantID(context.Background(), tenantA), "enqueue")
	require.NoError(t, r.WithTenant(ctx, func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, tenantArgs{}, nil)
		return err
	}))
	enqueue.End()

	select {
	case s := <-w.out:
		require.NoError(t, s.err)
		require.True(t, s.ok)
		require.Equal(t, tenantA, s.tenant)
		require.Equal(t, tenantA.String(), s.setting)
	case <-time.After(15 * time.Second):
		t.Fatal("job not worked")
	}

	require.Eventually(t, func() bool {
		for _, s := range spans.Ended() {
			if s.Name() != "river.work/test_tenant" {
				continue
			}
			for _, l := range s.Links() {
				if l.SpanContext.TraceID() == enqueue.SpanContext().TraceID() {
					return true
				}
			}
		}
		return false
	}, 5*time.Second, 20*time.Millisecond, "work span linked to the enqueuer's trace")
}

// A job enqueued without tenant (system job) runs without tenant.
func TestWorker_SystemJobHasNoTenant(t *testing.T) {
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	w := &tenantWorker{runner: r, out: make(chan seen, 1)}
	client := startWorker(t, d, w, jobs.Config{})

	require.NoError(t, r.WithoutTenant(context.Background(), "test.system", func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, tenantArgs{}, nil)
		return err
	}))
	select {
	case s := <-w.out:
		require.False(t, s.ok)
		require.ErrorIs(t, s.err, tenancy.ErrNoTenant)
	case <-time.After(15 * time.Second):
		t.Fatal("job not worked")
	}
}

type blockArgs struct{}

func (blockArgs) Kind() string { return "test_block" }

// blockWorker runs until its context is cancelled.
type blockWorker struct {
	river.WorkerDefaults[blockArgs]
	started chan struct{}
}

func (w *blockWorker) Work(ctx context.Context, _ *river.Job[blockArgs]) error {
	close(w.started)
	<-ctx.Done()
	return ctx.Err()
}

// Acceptance criterion 6 (with a short timeout): Stop waits for running jobs, then
// cancels them; a cancelled job is not lost but goes back to the queue.
func TestStop_CancelsRunningJobsWhichStayQueued(t *testing.T) {
	ctx := context.Background()
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	w := &blockWorker{started: make(chan struct{})}
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, w)
	client, err := jobs.New(d.AppPool, jobs.Config{Logger: discard, Workers: workers, Queues: jobs.DefaultQueues(), StopTimeout: 500 * time.Millisecond})
	require.NoError(t, err)
	require.NoError(t, client.Start(ctx))

	require.NoError(t, r.WithoutTenant(ctx, "test.enqueue", func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, blockArgs{}, nil)
		return err
	}))
	<-w.started

	start := time.Now()
	require.NoError(t, client.Stop(ctx))
	require.Less(t, time.Since(start), 3*time.Second)

	var state string
	require.NoError(t, d.Pool.QueryRow(ctx, `SELECT state::text FROM river_job WHERE kind = 'test_block'`).Scan(&state))
	require.Contains(t, []string{"available", "retryable"}, state, "the job will run again")
}

func TestConfig_DefaultStopTimeout(t *testing.T) {
	require.Equal(t, 10*time.Second, jobs.StopTimeout)
}

type slowArgs struct{}

func (slowArgs) Kind() string { return "test_slow" }

// slowWorker takes a while but finishes well inside StopTimeout.
type slowWorker struct {
	river.WorkerDefaults[slowArgs]
	started chan struct{}
}

func (w *slowWorker) Work(ctx context.Context, _ *river.Job[slowArgs]) error {
	close(w.started)
	select {
	case <-time.After(time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// SIGTERM cancels the context the client was started with. A running job that finishes
// inside StopTimeout must still complete instead of being cancelled at once.
func TestStop_SignalLetsRunningJobsFinish(t *testing.T) {
	d := testdb.NewMigrated(t)
	r := tx.NewRunner(d.AppPool, discard)
	w := &slowWorker{started: make(chan struct{})}
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, w)
	client, err := jobs.New(d.AppPool, jobs.Config{Logger: discard, Workers: workers, Queues: jobs.DefaultQueues()})
	require.NoError(t, err)

	signalCtx, signal := context.WithCancel(context.Background())
	require.NoError(t, client.Start(signalCtx))
	require.NoError(t, r.WithoutTenant(context.Background(), "test.enqueue", func(ctx context.Context) error {
		_, err := client.InsertTx(ctx, slowArgs{}, nil)
		return err
	}))
	<-w.started

	signal() // what SIGTERM does
	require.NoError(t, client.Stop(signalCtx))

	var state string
	require.NoError(t, d.Pool.QueryRow(context.Background(), `SELECT state::text FROM river_job WHERE kind = 'test_slow'`).Scan(&state))
	require.Equal(t, "completed", state)
}

type periodicArgs struct{}

func (periodicArgs) Kind() string { return "test_periodic" }

type periodicWorker struct {
	river.WorkerDefaults[periodicArgs]
	ran chan struct{}
}

func (w *periodicWorker) Work(context.Context, *river.Job[periodicArgs]) error {
	w.ran <- struct{}{}
	return nil
}

// Spec 0003: Config.PeriodicJobs schedules jobs (cleanup_auth runs daily).
func TestPeriodicJobs(t *testing.T) {
	d := testdb.NewMigrated(t)
	w := &periodicWorker{ran: make(chan struct{}, 1)}
	workers := jobs.NewWorkers()
	jobs.AddWorker(workers, w)
	client, err := jobs.New(d.AppPool, jobs.Config{
		Logger: discard, Workers: workers, Queues: jobs.DefaultQueues(),
		PeriodicJobs: []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return periodicArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true})},
	})
	require.NoError(t, err)
	require.NoError(t, client.Start(context.Background()))
	t.Cleanup(func() { _ = client.Stop(context.Background()) })
	select {
	case <-w.ran:
	case <-time.After(15 * time.Second):
		t.Fatal("the periodic job did not run on start")
	}
}
