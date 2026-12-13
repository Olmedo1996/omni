// Package jobs adapts receipt processing to River: the job args, the Enqueuer that inserts
// them in the caller's transaction and the worker.
package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/channels/app"
	"github.com/Olmedo1996/omni/internal/modules/channels/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// MaxAttempts of a receipt: with River's backoff they span about a day.
const MaxAttempts = 10

// ProcessReceiptArgs enqueue the processing of one receipt: ids only, never the message.
// Unique per receipt while pending, so a receipt is never queued twice.
type ProcessReceiptArgs struct {
	Tenant    uuid.UUID `json:"tenant_id" river:"unique"`
	ReceiptID uuid.UUID `json:"receipt_id" river:"unique"`
}

var _ jobs.TenantArgs = ProcessReceiptArgs{}

// Kind is the job kind.
func (ProcessReceiptArgs) Kind() string { return "channels.process_receipt" }

// TenantID is the company of the receipt (part of the uniqueness).
func (a ProcessReceiptArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts sets the default queue, bounded attempts and uniqueness while not finished.
func (ProcessReceiptArgs) InsertOpts() river.InsertOpts {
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

// EnqueueProcess inserts the job in the transaction of ctx.
func (e Enqueuer) EnqueueProcess(ctx context.Context, tenantID, receiptID uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("channels: no jobs client to enqueue the receipt")
	}
	_, err := e.Jobs.InsertTx(ctx, ProcessReceiptArgs{Tenant: tenantID, ReceiptID: receiptID}, nil)
	return err
}

// Processor is what the worker needs (*app.Service).
type Processor interface {
	Process(ctx context.Context, tenantID, receiptID uuid.UUID) error
	GiveUp(ctx context.Context, tenantID, receiptID uuid.UUID) error
}

// AddWorker registers the worker of receipts.
func AddWorker(ws *jobs.Workers, p Processor) {
	jobs.AddWorker(ws, &worker{p: p})
}

type worker struct {
	river.WorkerDefaults[ProcessReceiptArgs]
	p Processor
}

// Work processes the receipt. A job whose company does not match its args is cancelled
// (no retries). On the last attempt a failing receipt is marked failed so it shows up.
func (w *worker) Work(ctx context.Context, job *river.Job[ProcessReceiptArgs]) error {
	err := w.p.Process(ctx, job.Args.Tenant, job.Args.ReceiptID)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case job.Attempt >= job.MaxAttempts:
		if gerr := w.p.GiveUp(ctx, job.Args.Tenant, job.Args.ReceiptID); gerr != nil {
			return gerr
		}
		return nil
	}
	return err
}
