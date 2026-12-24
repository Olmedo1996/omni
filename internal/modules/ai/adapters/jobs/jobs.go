// Package jobs adapts the daily purge of AI usage older than 13 months to River.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeArgs is the daily purge of old AI usage older than 13 months (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "ai.purge_usage" }

// Purger is the purge use case (*app.Service).
type Purger interface {
	PurgeUsage(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.p.PurgeUsage(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "AI usage older than 13 months purged", slog.Int64("deleted", n))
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

// PurgeCopilotArgs is the daily purge of copilot chats older than 30 days (global: it visits
// each company).
type PurgeCopilotArgs struct{}

// Kind is the job kind.
func (PurgeCopilotArgs) Kind() string { return "ai.purge_copilot" }

// CopilotPurger is the purge use case of the copilot chats (*app.Service).
type CopilotPurger interface {
	PurgeCopilot(ctx context.Context) (int64, error)
}

type purgeCopilotWorker struct {
	river.WorkerDefaults[PurgeCopilotArgs]
	p      CopilotPurger
	logger *slog.Logger
}

func (w *purgeCopilotWorker) Work(ctx context.Context, _ *river.Job[PurgeCopilotArgs]) error {
	n, err := w.p.PurgeCopilot(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "copilot chats older than 30 days purged", slog.Int64("deleted", n))
	return nil
}

// AddPurgeCopilotWorker registers the purge worker of the copilot chats.
func AddPurgeCopilotWorker(ws *jobs.Workers, p CopilotPurger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeCopilotWorker{p: p, logger: logger})
}

// PurgeCopilotPeriodicJob runs the purge of the copilot chats every 24 hours and once when the
// leader starts.
func PurgeCopilotPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeCopilotArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
