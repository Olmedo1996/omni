// Package jobs adapts the connection health checks and the re-encryption to River (spec
// 0023): the job args, the Enqueuer that inserts them in the caller's transaction and the
// workers.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/integrations/app"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// CheckMaxAttempts of a health check: a failed one is retried soon, then the next
// scheduler pass takes over.
const CheckMaxAttempts = 3

// CheckConnectionArgs enqueue the health check of one connection: ids only. The
// scheduler's checks are unique per connection while not finished. A check that was asked
// carries when (Asked) and is its own job: taken for a running one, it was lost when that
// one had already read the connection. The claim keeps two checks from running at once.
type CheckConnectionArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	ConnectionID uuid.UUID `json:"connection_id" river:"unique"`
	Asked        time.Time `json:"asked_at,omitzero" river:"unique"`
}

var _ jobs.TenantArgs = CheckConnectionArgs{}

// Kind is the job kind.
func (CheckConnectionArgs) Kind() string { return "integrations.check_connection" }

// TenantID is the company of the connection.
func (a CheckConnectionArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts sets bounded attempts and uniqueness while the job is not finished.
func (CheckConnectionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: CheckMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateScheduled, rivertype.JobStateRetryable,
		}},
	}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.HealthJobs.
type Enqueuer struct{ Jobs Inserter }

var _ app.HealthJobs = Enqueuer{}

// EnqueueHealthCheck inserts the check of a connection in the transaction of ctx.
func (e Enqueuer) EnqueueHealthCheck(ctx context.Context, tenant, connection uuid.UUID, asked time.Time) error {
	if e.Jobs == nil {
		return errors.New("integrations: no jobs client to enqueue the health check")
	}
	_, err := e.Jobs.InsertTx(ctx, CheckConnectionArgs{Tenant: tenant, ConnectionID: connection, Asked: asked.UTC()}, nil)
	return err
}

// Checker is the health use case (*app.Service).
type Checker interface {
	CheckConnection(ctx context.Context, tenant, id uuid.UUID) error
	ScheduleHealthChecks(ctx context.Context) (int, error)
	Reencrypt(ctx context.Context) (int, error)
}

type checkWorker struct {
	river.WorkerDefaults[CheckConnectionArgs]
	c Checker
}

// Work checks the connection. A job whose company does not match its args is cancelled.
func (w *checkWorker) Work(ctx context.Context, job *river.Job[CheckConnectionArgs]) error {
	err := w.c.CheckConnection(ctx, job.Args.Tenant, job.Args.ConnectionID)
	switch {
	case errors.Is(err, app.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case errors.Is(err, app.ErrCheckAgain):
		// A check was asked while this one ran and may have been taken for it: run again.
		return river.JobSnooze(time.Second)
	case errors.Is(err, app.ErrCheckBusy):
		if job.Args.Asked.IsZero() {
			return nil // the running check does the scheduler's work
		}
		return river.JobSnooze(time.Second) // an asked check waits for the running one
	}
	return err
}

// Timeout leaves room for the provider call (10 s) and two short transactions.
func (w *checkWorker) Timeout(*river.Job[CheckConnectionArgs]) time.Duration { return time.Minute }

// ScheduleArgs is the hourly job that enqueues the due checks (global: it visits each company).
type ScheduleArgs struct{}

// Kind is the job kind.
func (ScheduleArgs) Kind() string { return "integrations.schedule_health_checks" }

type scheduleWorker struct {
	river.WorkerDefaults[ScheduleArgs]
	c      Checker
	logger *slog.Logger
}

func (w *scheduleWorker) Work(ctx context.Context, _ *river.Job[ScheduleArgs]) error {
	n, err := w.c.ScheduleHealthChecks(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "connection health checks scheduled", slog.Int("connections", n))
	return nil
}

// ReencryptArgs is the daily re-encryption of credentials sealed with an old key.
type ReencryptArgs struct{}

// Kind is the job kind.
func (ReencryptArgs) Kind() string { return "integrations.reencrypt_credentials" }

type reencryptWorker struct {
	river.WorkerDefaults[ReencryptArgs]
	c Checker
}

func (w *reencryptWorker) Work(ctx context.Context, _ *river.Job[ReencryptArgs]) error {
	_, err := w.c.Reencrypt(ctx)
	return err
}

// AddWorkers registers the workers of the health checks and the re-encryption.
func AddWorkers(ws *jobs.Workers, c Checker, logger *slog.Logger) {
	jobs.AddWorker(ws, &checkWorker{c: c})
	jobs.AddWorker(ws, &scheduleWorker{c: c, logger: logger})
	jobs.AddWorker(ws, &reencryptWorker{c: c})
}

// PeriodicJobs are the hourly scheduler of checks and the daily re-encryption, both run
// once when the leader starts.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ScheduleArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ReencryptArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
}
