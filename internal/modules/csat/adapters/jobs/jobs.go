// Package jobs adapts the jobs of satisfaction surveys to River (spec 0042): deciding and
// sending the survey of one resolution, and the daily purge of unanswered surveys.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/csat/app"
	"github.com/Olmedo1996/omni/internal/modules/csat/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeEvery is how often unanswered surveys are purged.
const PurgeEvery = 24 * time.Hour

var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// SendArgs is one resolution to decide a survey for. Ids only.
type SendArgs struct {
	Tenant         uuid.UUID `json:"tenant_id" river:"unique"`
	ConversationID uuid.UUID `json:"conversation_id"`
	EventID        uuid.UUID `json:"event_id" river:"unique"`
}

var _ jobs.TenantArgs = SendArgs{}

// Kind is the job kind.
func (SendArgs) Kind() string { return "csat.send" }

// TenantID is the company of the resolution.
func (a SendArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one decision per resolution while one waits.
func (SendArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 8,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("csat: no jobs client")

// EnqueueSend inserts the decision of a resolution in the transaction of ctx.
func (e Enqueuer) EnqueueSend(ctx context.Context, j app.SendJob) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, SendArgs{Tenant: j.TenantID, ConversationID: j.ConversationID, EventID: j.EventID}, nil)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Send(ctx context.Context, j app.SendJob) error
	Purge(ctx context.Context) (int64, error)
}

// PurgeArgs is the daily purge (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "csat.purge" }

// InsertOpts keeps a failed purge from being retried: the next one comes tomorrow.
func (PurgeArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &sendWorker{r: r})
	jobs.AddWorker(ws, &purgeWorker{r: r})
}

// PurgePeriodicJob runs the purge every PurgeEvery and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(PurgeEvery),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type sendWorker struct {
	river.WorkerDefaults[SendArgs]
	r Runner
}

func (w *sendWorker) Work(ctx context.Context, job *river.Job[SendArgs]) error {
	err := w.r.Send(ctx, app.SendJob{TenantID: job.Args.Tenant, ConversationID: job.Args.ConversationID, EventID: job.Args.EventID})
	switch {
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case errors.Is(err, domain.ErrNotFound):
		return nil
	}
	return err
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	r Runner
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	_, err := w.r.Purge(ctx)
	return err
}
