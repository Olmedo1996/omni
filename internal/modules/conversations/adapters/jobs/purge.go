package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeBulkArgs is the daily purge of old bulk operations (global: it visits each company).
type PurgeBulkArgs struct{}

// Kind is the job kind.
func (PurgeBulkArgs) Kind() string { return "conversations.purge_bulk_operations" }

// BulkPurger is the purge use case (*app.Service).
type BulkPurger interface {
	PurgeBulk(ctx context.Context) (int64, error)
}

type purgeBulkWorker struct {
	river.WorkerDefaults[PurgeBulkArgs]
	p      BulkPurger
	logger *slog.Logger
}

func (w *purgeBulkWorker) Work(ctx context.Context, _ *river.Job[PurgeBulkArgs]) error {
	n, err := w.p.PurgeBulk(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "bulk operations purged", slog.Int64("deleted", n))
	return nil
}

// AddPurgeBulkWorker registers the purge worker.
func AddPurgeBulkWorker(ws *jobs.Workers, p BulkPurger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeBulkWorker{p: p, logger: logger})
}

// PurgeBulkPeriodicJob runs the purge every 24 hours and once when the leader starts.
func PurgeBulkPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeBulkArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
