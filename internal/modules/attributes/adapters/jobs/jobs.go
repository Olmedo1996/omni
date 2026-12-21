// Package jobs adapts the cleaning of the values of a deleted attribute to River (spec 0038 §5.5).
package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/attributes/app"
	"github.com/Olmedo1996/omni/internal/modules/attributes/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeArgs is the cleaning of the values of one deleted attribute. The key is a name an admin
// chose, never a value.
type PurgeArgs struct {
	Tenant uuid.UUID `json:"tenant_id"`
	Model  string    `json:"model"`
	Key    string    `json:"key"`
}

var _ jobs.TenantArgs = PurgeArgs{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "attributes.purge_values" }

// TenantID is the company of the attribute.
func (a PurgeArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts retries a failed cleaning a few times.
func (PurgeArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 10} }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("attributes: no jobs client")

// EnqueuePurge inserts the cleaning in the transaction of ctx.
func (e Enqueuer) EnqueuePurge(ctx context.Context, p app.Purge) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, PurgeArgs{Tenant: p.TenantID, Model: string(p.Model), Key: p.Key}, nil)
	return err
}

// Purger is what the worker needs (*app.Service).
type Purger interface {
	PurgeValues(ctx context.Context, p app.Purge) error
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p Purger
}

func (w *purgeWorker) Work(ctx context.Context, job *river.Job[PurgeArgs]) error {
	err := w.p.PurgeValues(ctx, app.Purge{TenantID: job.Args.Tenant, Model: domain.Model(job.Args.Model), Key: job.Args.Key})
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, p Purger) { jobs.AddWorker(ws, &purgeWorker{p: p}) }
