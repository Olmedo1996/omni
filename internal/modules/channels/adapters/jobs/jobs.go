// Package jobs adapts receipt processing to River: the job args, the Enqueuer that inserts
// them in the caller's transaction and the worker.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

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
	// Replay is how many times an administrator re-queued the receipt (0 for the first
	// delivery). It is part of the uniqueness so a replay is not swallowed by the previous
	// job while River is still marking it completed.
	Replay int32 `json:"replay,omitempty" river:"unique"`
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

// EnqueueReplay inserts the job of the n-th replay of a receipt in the transaction of ctx.
func (e Enqueuer) EnqueueReplay(ctx context.Context, tenantID, receiptID uuid.UUID, n int32) error {
	if e.Jobs == nil {
		return errors.New("channels: no jobs client to enqueue the receipt")
	}
	_, err := e.Jobs.InsertTx(ctx, ProcessReceiptArgs{Tenant: tenantID, ReceiptID: receiptID, Replay: n}, nil)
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
	var snooze *domain.SnoozeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &snooze):
		return river.JobSnooze(snooze.After)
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

// PurgeArgs is the daily retention job of finished receipts (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "channels.purge_receipts" }

// Purger is the retention use case (*app.Service).
type Purger interface {
	PurgeReceipts(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.p.PurgeReceipts(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "webhook receipts purged", slog.Int64("deleted", n))
	return nil
}

// AddPurgeWorker registers the retention worker.
func AddPurgeWorker(ws *jobs.Workers, p Purger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeWorker{p: p, logger: logger})
}

// PurgePeriodicJob runs the retention every 24 hours and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// PollArgs is the periodic job that leases due mailboxes of every company (spec 0035).
type PollArgs struct{}

// Kind is the job kind.
func (PollArgs) Kind() string { return "channels.poll" }

// InsertOpts keeps a single poll waiting at a time.
func (PollArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// PullArgs read one mailbox: ids only. Unique per mailbox while not finished.
type PullArgs struct {
	Tenant     uuid.UUID `json:"tenant_id" river:"unique"`
	Connection uuid.UUID `json:"connection_id" river:"unique"`
}

var _ jobs.TenantArgs = PullArgs{}

// Kind is the job kind.
func (PullArgs) Kind() string { return "channels.pull" }

// TenantID is the company of the mailbox.
func (a PullArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts makes a failed pull wait for the next poll instead of River retries.
func (PullArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// EnqueuePull implements app.PullEnqueuer.
func (e Enqueuer) EnqueuePull(ctx context.Context, tenantID, connection uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("channels: no jobs client to enqueue the pull")
	}
	_, err := e.Jobs.InsertTx(ctx, PullArgs{Tenant: tenantID, Connection: connection}, nil)
	return err
}

// Puller is what the pull workers need (*app.Service).
type Puller interface {
	Poll(ctx context.Context) (int, error)
	Pull(ctx context.Context, tenantID, connection uuid.UUID) error
}

type pollWorker struct {
	river.WorkerDefaults[PollArgs]
	p Puller
}

func (w *pollWorker) Work(ctx context.Context, _ *river.Job[PollArgs]) error {
	_, err := w.p.Poll(ctx)
	return err
}

type pullWorker struct {
	river.WorkerDefaults[PullArgs]
	p Puller
}

// Timeout gives a slow mail server room: a whole IMAP session is bounded by the reader.
func (w *pullWorker) Timeout(*river.Job[PullArgs]) time.Duration { return 5 * time.Minute }

func (w *pullWorker) Work(ctx context.Context, job *river.Job[PullArgs]) error {
	err := w.p.Pull(ctx, job.Args.Tenant, job.Args.Connection)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// AddPullWorkers registers the poll and pull workers.
func AddPullWorkers(ws *jobs.Workers, p Puller) {
	jobs.AddWorker(ws, &pollWorker{p: p})
	jobs.AddWorker(ws, &pullWorker{p: p})
}

// PollPeriodicJob leases due mailboxes every interval.
func PollPeriodicJob(interval time.Duration) *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(interval),
		func() (river.JobArgs, *river.InsertOpts) { return PollArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
