package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// ReencryptArgs is the daily re-encryption of client secrets sealed with an old key (spec
// 0023 §4). Global: it visits each company in its own transactions.
type ReencryptArgs struct{}

// Kind is the job kind.
func (ReencryptArgs) Kind() string { return "sso.reencrypt_secrets" }

// Reencrypter is the re-encryption use case (*app.Service).
type Reencrypter interface {
	Reencrypt(ctx context.Context) (int, error)
}

type reencryptWorker struct {
	river.WorkerDefaults[ReencryptArgs]
	r      Reencrypter
	logger *slog.Logger
}

func (w *reencryptWorker) Work(ctx context.Context, _ *river.Job[ReencryptArgs]) error {
	n, err := w.r.Reencrypt(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "sso secrets re-encryption", slog.Int("secrets", n))
	return nil
}

// AddReencryptWorker registers the re-encryption worker.
func AddReencryptWorker(ws *jobs.Workers, r Reencrypter, logger *slog.Logger) {
	jobs.AddWorker(ws, &reencryptWorker{r: r, logger: logger})
}

// ReencryptPeriodicJob runs the re-encryption every 24 hours, and once when the leader
// starts, so a new key takes over the day it is deployed.
func ReencryptPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return ReencryptArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
