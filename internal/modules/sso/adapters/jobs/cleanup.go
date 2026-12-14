// Package jobs holds the River jobs of the sso module.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// CleanupArgs is the hourly removal of expired login attempts (spec 0022 §8).
type CleanupArgs struct{}

// Kind is the job kind.
func (CleanupArgs) Kind() string { return "sso.cleanup_attempts" }

// Cleaner is the cleanup use case (*app.Service).
type Cleaner interface {
	DeleteExpiredAttempts(ctx context.Context) (int64, error)
}

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	c      Cleaner
	logger *slog.Logger
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	n, err := w.c.DeleteExpiredAttempts(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "sso attempts cleanup", slog.Int64("attempts_deleted", n))
	return nil
}

// AddCleanupWorker registers the cleanup worker.
func AddCleanupWorker(ws *jobs.Workers, c Cleaner, logger *slog.Logger) {
	jobs.AddWorker(ws, &cleanupWorker{c: c, logger: logger})
}

// CleanupPeriodicJob runs the cleanup every hour (idempotent).
func CleanupPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
