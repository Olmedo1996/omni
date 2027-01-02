package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// ScheduledEvery is how often the scheduled messages whose time came are sent (spec 0083):
// one goes at most this late.
const ScheduledEvery = 30 * time.Second

// SendScheduledArgs sends the scheduled messages whose time came (global: it visits each
// company). Two runs at once are harmless: each message is locked and checked again.
type SendScheduledArgs struct{}

// Kind is the job kind.
func (SendScheduledArgs) Kind() string { return "conversations.send_scheduled" }

// InsertOpts says a failed run is not retried: the next one comes in ScheduledEvery.
func (SendScheduledArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// ScheduledSender is the use case (*app.Service).
type ScheduledSender interface {
	SendDueScheduled(ctx context.Context, limit int) (int, error)
}

// scheduledBatch bounds the messages sent per company and run.
const scheduledBatch = 100

type scheduledWorker struct {
	river.WorkerDefaults[SendScheduledArgs]
	s      ScheduledSender
	logger *slog.Logger
}

func (w *scheduledWorker) Work(ctx context.Context, _ *river.Job[SendScheduledArgs]) error {
	n, err := w.s.SendDueScheduled(ctx, scheduledBatch)
	if n > 0 {
		w.logger.InfoContext(ctx, "scheduled messages sent", slog.Int("sent", n))
	}
	return err
}

// Timeout leaves room for a batch per company.
func (w *scheduledWorker) Timeout(*river.Job[SendScheduledArgs]) time.Duration {
	return 5 * time.Minute
}

// AddScheduledWorker registers the worker.
func AddScheduledWorker(ws *jobs.Workers, s ScheduledSender, logger *slog.Logger) {
	jobs.AddWorker(ws, &scheduledWorker{s: s, logger: logger})
}

// SendScheduledPeriodicJob runs every ScheduledEvery and once when the leader starts.
func SendScheduledPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(ScheduledEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SendScheduledArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
