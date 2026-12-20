package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// CleanupArgs is the daily cleanup of old sessions and tokens.
type CleanupArgs struct{}

// Kind is the job kind.
func (CleanupArgs) Kind() string { return "identity.cleanup_auth" }

// Cleaner is the cleanup use case (*app.Service).
type Cleaner interface {
	Cleanup(ctx context.Context) (sessions, tokens int64, err error)
	// ReencryptMFASecrets re-seals two-step secrets sealed with an old key (spec 0036 §8).
	ReencryptMFASecrets(ctx context.Context, limit int32) (int, error)
}

// reencryptBatch bounds the secrets re-sealed per run; the next day goes on.
const reencryptBatch = 1000

type cleanupWorker struct {
	river.WorkerDefaults[CleanupArgs]
	c      Cleaner
	logger *slog.Logger
}

func (w *cleanupWorker) Work(ctx context.Context, _ *river.Job[CleanupArgs]) error {
	sessions, tokens, err := w.c.Cleanup(ctx)
	if err != nil {
		return err
	}
	resealed, err := w.c.ReencryptMFASecrets(ctx, reencryptBatch)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "auth cleanup", slog.Int64("sessions_deleted", sessions), slog.Int64("tokens_deleted", tokens),
		slog.Int("mfa_secrets_resealed", resealed))
	return nil
}

// AddCleanupWorker registers the cleanup worker.
func AddCleanupWorker(ws *jobs.Workers, c Cleaner, logger *slog.Logger) {
	jobs.AddWorker(ws, &cleanupWorker{c: c, logger: logger})
}

// CleanupPeriodicJob runs the cleanup every 24 hours, and once when the leader starts
// (idempotent: deleting what is already deleted does nothing).
func CleanupPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return CleanupArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
