// Package jobs runs the SLA check (spec 0034 §6) on River.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// CheckArgs evaluates the SLA cycles that changed or whose deadline came (global: it visits
// each company). Two runs at once take different cycles.
type CheckArgs struct{}

// Kind is the job kind.
func (CheckArgs) Kind() string { return "sla.check" }

// Checker is the use case (*app.Service).
type Checker interface {
	Check(ctx context.Context) (int, error)
}

type checkWorker struct {
	river.WorkerDefaults[CheckArgs]
	c      Checker
	logger *slog.Logger
}

func (w *checkWorker) Work(ctx context.Context, _ *river.Job[CheckArgs]) error {
	n, err := w.c.Check(ctx)
	if n > 0 {
		w.logger.DebugContext(ctx, "sla cycles checked", slog.Int("cycles", n))
	}
	return err
}

// AddWorkers registers the worker.
func AddWorkers(ws *jobs.Workers, c Checker, logger *slog.Logger) {
	jobs.AddWorker(ws, &checkWorker{c: c, logger: logger})
}

// CheckEvery is how often deadlines are looked at: a miss shows at most this late.
const CheckEvery = 15 * time.Second

// CheckPeriodicJob runs every CheckEvery.
func CheckPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(CheckEvery),
		func() (river.JobArgs, *river.InsertOpts) { return CheckArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
