// Package jobs holds the River jobs of the inboxes module.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeOAuthArgs is the daily removal of expired mailbox sign-in attempts (spec 0044 §8).
type PurgeOAuthArgs struct{}

// Kind is the job kind.
func (PurgeOAuthArgs) Kind() string { return "inboxes.purge_oauth_attempts" }

// Purger is the use case (*app.Service).
type Purger interface {
	PurgeOAuthAttempts(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeOAuthArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeOAuthArgs]) error {
	n, err := w.p.PurgeOAuthAttempts(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "inboxes oauth attempts purged", slog.Int64("attempts_deleted", n))
	return nil
}

// AddWorkers registers the module's workers.
func AddWorkers(ws *jobs.Workers, p Purger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeWorker{p: p, logger: logger})
}

// PeriodicJobs are the module's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeOAuthArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})}
}
