// Package jobs adapts the delivery of outgoing messages to River (spec 0012).
package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// MaxAttempts of a delivery.
const MaxAttempts = 8

// DeliverArgs queue the delivery of one message: ids only, never the text.
type DeliverArgs struct {
	Tenant  uuid.UUID `json:"tenant_id" river:"unique"`
	Message uuid.UUID `json:"message_id" river:"unique"`
}

var _ jobs.TenantArgs = DeliverArgs{}

// Kind is the job kind.
func (DeliverArgs) Kind() string { return "conversations.deliver_message" }

// TenantID is the company of the message.
func (a DeliverArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts sets bounded attempts and uniqueness while not finished.
func (DeliverArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: MaxAttempts,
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

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

// EnqueueDelivery inserts the job in the transaction of ctx.
func (e Enqueuer) EnqueueDelivery(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("conversations: no jobs client to enqueue the delivery")
	}
	_, err := e.Jobs.InsertTx(ctx, DeliverArgs{Tenant: tenantID, Message: messageID}, nil)
	return err
}

// Deliverer is what the worker needs (*app.Service).
type Deliverer interface {
	Deliver(ctx context.Context, tenantID, messageID uuid.UUID) error
	GiveUp(ctx context.Context, tenantID, messageID uuid.UUID) error
}

// AddWorker registers the delivery worker.
func AddWorker(ws *jobs.Workers, d Deliverer) { jobs.AddWorker(ws, &worker{d: d}) }

type worker struct {
	river.WorkerDefaults[DeliverArgs]
	d Deliverer
}

// Work delivers the message. On the last attempt the message is marked failed so the agent sees it.
func (w *worker) Work(ctx context.Context, job *river.Job[DeliverArgs]) error {
	err := w.d.Deliver(ctx, job.Args.Tenant, job.Args.Message)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case job.Attempt >= job.MaxAttempts:
		return w.d.GiveUp(ctx, job.Args.Tenant, job.Args.Message)
	}
	return err
}
