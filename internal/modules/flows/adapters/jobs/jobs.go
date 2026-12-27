// Package jobs adapts the jobs of flows to River (spec 0063): the advance of one run, the
// sweep of every minute that queues the runs whose time came, and the daily purge of old
// runs.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/flows/app"
	"github.com/Olmedo1996/omni/internal/modules/flows/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// SweepEvery is how often the runs whose time came are queued.
const SweepEvery = time.Minute

// waiting are the states in which a second advance with the same args is not inserted.
var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// AdvanceArgs is the next move of one run. Ids only. Mark tells moves apart: 0 for the
// start, the seq of a message of the contact, or minus the time of a limit that came; so a
// message that arrives while an advance runs queues one more, which reads it.
type AdvanceArgs struct {
	Tenant uuid.UUID `json:"tenant_id" river:"unique"`
	Run    uuid.UUID `json:"run_id" river:"unique"`
	Mark   int64     `json:"mark" river:"unique"`
}

var _ jobs.TenantArgs = AdvanceArgs{}

// Kind is the job kind.
func (AdvanceArgs) Kind() string { return "flows.advance" }

// TenantID is the company of the run.
func (a AdvanceArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts keeps one advance per run waiting.
func (AdvanceArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 5,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// SweepArgs queues the runs whose time came (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "flows.sweep" }

// InsertOpts keeps a failed sweep from being retried: the next one comes in a minute.
func (SweepArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// PurgeArgs deletes the ended runs older than 13 months (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "flows.purge_runs" }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("flows: no jobs client")

// EnqueueAdvance implements app.Enqueuer.
func (e Enqueuer) EnqueueAdvance(ctx context.Context, tenant, run uuid.UUID, mark int64) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, AdvanceArgs{Tenant: tenant, Run: run, Mark: mark}, nil)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Advance(ctx context.Context, tenant, run uuid.UUID) error
	Sweep(ctx context.Context) (int, error)
	Purge(ctx context.Context) (int64, error)
}

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &advanceWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r})
	jobs.AddWorker(ws, &purgeWorker{r: r})
}

// PeriodicJobs are the sweep every minute and the daily purge.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(SweepEvery),
			func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
}

type advanceWorker struct {
	river.WorkerDefaults[AdvanceArgs]
	r Runner
}

func (w *advanceWorker) Work(ctx context.Context, job *river.Job[AdvanceArgs]) error {
	err := w.r.Advance(ctx, job.Args.Tenant, job.Args.Run)
	if errors.Is(err, domain.ErrJobTenant) {
		return river.JobCancel(err)
	}
	return err
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r Runner
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.r.Sweep(ctx)
	return err
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	r Runner
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.r.Purge(ctx)
	return err
}
