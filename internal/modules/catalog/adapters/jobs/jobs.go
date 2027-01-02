// Package jobs runs the catalog's background work (spec 0078): the periodic sweep that expires
// the sent orders whose payment link's time is over.
package jobs

import (
	"context"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// ExpireEvery is how often the sweep looks for expired links: an order expires at most this
// late.
const ExpireEvery = time.Minute

// ExpireArgs is the periodic sweep (global: it visits each company).
type ExpireArgs struct{}

// Kind is the job kind.
func (ExpireArgs) Kind() string { return "catalog.expire" }

// InsertOpts keeps a sweep that is still waiting from being repeated.
func (ExpireArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// Runner is what the worker needs (*app.Service).
type Runner interface {
	ExpireDue(ctx context.Context) error
}

// AddWorkers registers the workers.
func AddWorkers(ws *jobs.Workers, r Runner) { jobs.AddWorker(ws, &expireWorker{r: r}) }

// ExpirePeriodicJob runs the sweep every ExpireEvery.
func ExpirePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(ExpireEvery),
		func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil }, &river.PeriodicJobOpts{RunOnStart: true})
}

type expireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	r Runner
}

// A sweep also calls the providers to close the links, one at a time.
func (w *expireWorker) Timeout(*river.Job[ExpireArgs]) time.Duration { return 5 * time.Minute }

func (w *expireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	return w.r.ExpireDue(ctx)
}
