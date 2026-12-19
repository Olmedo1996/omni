package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// WakeSnoozedArgs opens again the snoozed conversations whose time came (spec 0031;
// global: it visits each company). Two runs at once are harmless: each conversation is
// locked and checked again before it opens.
type WakeSnoozedArgs struct{}

// Kind is the job kind.
func (WakeSnoozedArgs) Kind() string { return "conversations.wake_snoozed" }

// Waker is the use case (*app.Service).
type Waker interface {
	WakeSnoozed(ctx context.Context, limit int) (int, error)
}

// wakeBatch bounds the conversations opened per company and run.
const wakeBatch = 200

type wakeWorker struct {
	river.WorkerDefaults[WakeSnoozedArgs]
	w      Waker
	logger *slog.Logger
}

func (w *wakeWorker) Work(ctx context.Context, _ *river.Job[WakeSnoozedArgs]) error {
	n, err := w.w.WakeSnoozed(ctx, wakeBatch)
	if err != nil {
		return err
	}
	if n > 0 {
		w.logger.InfoContext(ctx, "snoozed conversations opened", slog.Int("opened", n))
	}
	return nil
}

// AddWakeWorker registers the worker.
func AddWakeWorker(ws *jobs.Workers, w Waker, logger *slog.Logger) {
	jobs.AddWorker(ws, &wakeWorker{w: w, logger: logger})
}

// WakeSnoozedPeriodicJob runs every minute.
func WakeSnoozedPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(time.Minute),
		func() (river.JobArgs, *river.InsertOpts) { return WakeSnoozedArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
