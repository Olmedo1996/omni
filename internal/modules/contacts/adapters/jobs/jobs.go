// Package jobs adapts the daily purge of merge undo data (spec 0037) to River.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeArgs is the daily purge of merge undo data (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "contacts.purge_merge_undo" }

// Purger is the purge use case.
type Purger interface {
	PurgeMergeUndo(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.p.PurgeMergeUndo(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "contact merge undo data purged", slog.Int64("merges", n))
	return nil
}

// AddPurgeWorker registers the purge worker.
func AddPurgeWorker(ws *jobs.Workers, p Purger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeWorker{p: p, logger: logger})
}

// PurgePeriodicJob runs the purge every 24 hours and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
