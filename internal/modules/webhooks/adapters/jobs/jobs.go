// Package jobs adapts the webhook jobs to River (spec 0043): one try of a delivery, and the
// daily purge of old deliveries.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/webhooks/app"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeEvery is how often old deliveries are purged.
const PurgeEvery = 24 * time.Hour

var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// DeliverArgs is one try of a delivery. Ids only.
type DeliverArgs struct {
	Tenant     uuid.UUID `json:"tenant_id" river:"unique"`
	DeliveryID uuid.UUID `json:"delivery_id" river:"unique"`
	Round      int32     `json:"round" river:"unique"`
	Attempt    int32     `json:"attempt" river:"unique"`
}

var _ jobs.TenantArgs = DeliverArgs{}

// Kind is the job kind.
func (DeliverArgs) Kind() string { return "webhooks.deliver" }

// TenantID is the company of the delivery.
func (a DeliverArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per try. A try that breaks before it records (the database, not
// the destination) runs again a few times; the destination's failures are retried by the
// service with their own waits.
func (DeliverArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("webhooks: no jobs client")

// EnqueueAttempt inserts a try in the transaction of ctx, to run at at.
func (e Enqueuer) EnqueueAttempt(ctx context.Context, j app.AttemptJob, at time.Time) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	opts := DeliverArgs{}.InsertOpts()
	if at.After(time.Now()) {
		opts.ScheduledAt = at
	}
	_, err := e.Jobs.InsertTx(ctx, DeliverArgs{Tenant: j.TenantID, DeliveryID: j.DeliveryID, Round: j.Round, Attempt: j.Attempt}, &opts)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Attempt(ctx context.Context, j app.AttemptJob) error
	Purge(ctx context.Context) (int64, error)
}

// PurgeArgs is the daily purge (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "webhooks.purge" }

// InsertOpts keeps a failed purge from being retried: the next one comes tomorrow.
func (PurgeArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &deliverWorker{r: r})
	jobs.AddWorker(ws, &purgeWorker{r: r})
}

// PurgePeriodicJob runs the purge every PurgeEvery and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(PurgeEvery),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type deliverWorker struct {
	river.WorkerDefaults[DeliverArgs]
	r Runner
}

// Timeout leaves room for the try and the two short transactions around it.
func (w *deliverWorker) Timeout(*river.Job[DeliverArgs]) time.Duration {
	return domain.Timeout + 20*time.Second
}

func (w *deliverWorker) Work(ctx context.Context, job *river.Job[DeliverArgs]) error {
	a := job.Args
	err := w.r.Attempt(ctx, app.AttemptJob{TenantID: a.Tenant, DeliveryID: a.DeliveryID, Round: a.Round, Attempt: a.Attempt})
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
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
