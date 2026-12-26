// Package jobs adapts the daily retention purge of the audit log to River (spec 0050).
package jobs

import (
	"context"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeEvery is how often old entries are purged.
const PurgeEvery = 24 * time.Hour

// Runner is what the worker needs (*app.Service).
type Runner interface {
	Purge(ctx context.Context) (int64, error)
}

// PurgeArgs is the daily purge (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "audit.purge" }

// InsertOpts keeps a failed purge from being retried: the next one comes tomorrow.
func (PurgeArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the worker of the module.
func AddWorkers(ws *jobs.Workers, r Runner) { jobs.AddWorker(ws, &purgeWorker{r: r}) }

// PurgePeriodicJob runs the purge every PurgeEvery.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(PurgeEvery),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil }, nil)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	r Runner
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.r.Purge(ctx)
	return err
}
