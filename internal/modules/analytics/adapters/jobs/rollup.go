// Package jobs runs the reports rollup (spec 0033 §6) on River.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// RollupArgs recomputes the daily aggregates of the days that have facts not rolled up yet
// (global: it visits each company with such facts). Two runs at once are harmless: they take
// different facts and wait for each other on the days they share.
type RollupArgs struct{}

// Kind is the job kind.
func (RollupArgs) Kind() string { return "analytics.rollup" }

// Roller is the use case (*app.Service).
type Roller interface {
	Rollup(ctx context.Context) (int, error)
}

type rollupWorker struct {
	river.WorkerDefaults[RollupArgs]
	r      Roller
	logger *slog.Logger
}

func (w *rollupWorker) Work(ctx context.Context, _ *river.Job[RollupArgs]) error {
	n, err := w.r.Rollup(ctx)
	if n > 0 {
		w.logger.DebugContext(ctx, "report facts rolled up", slog.Int("facts", n))
	}
	return err
}

// AddWorkers registers the worker.
func AddWorkers(ws *jobs.Workers, r Roller, logger *slog.Logger) {
	jobs.AddWorker(ws, &rollupWorker{r: r, logger: logger})
}

// RollupEvery is how often the aggregates catch up with the facts.
const RollupEvery = 30 * time.Second

// RollupPeriodicJob runs every RollupEvery.
func RollupPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(RollupEvery),
		func() (river.JobArgs, *river.InsertOpts) { return RollupArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
