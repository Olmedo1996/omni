// Package jobs adapts the attachments jobs to River: the download of an incoming file and
// the periodic sweep (spec 0029).
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/attachments/app"
	"github.com/Olmedo1996/omni/internal/modules/attachments/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// Fetch job limits: a provider that keeps failing gets a few retries with River's growing
// wait, and a large file has time to arrive.
const (
	FetchMaxAttempts = 6
	FetchTimeout     = 5 * time.Minute
	// SweepEvery is how often the sweep runs.
	SweepEvery = time.Hour
)

// FetchArgs queue the download of one incoming file: ids, and the kinds the inbox took
// when the file arrived.
type FetchArgs struct {
	Tenant     uuid.UUID `json:"tenant_id" river:"unique"`
	Attachment uuid.UUID `json:"attachment_id" river:"unique"`
	Connection uuid.UUID `json:"connection_id"`
	Accept     []string  `json:"accept,omitempty"`
	// AcceptAll is set when the inbox takes every kind (Accept is then empty).
	AcceptAll bool `json:"accept_all,omitempty"`
}

var _ jobs.TenantArgs = FetchArgs{}

// Kind is the job kind.
func (FetchArgs) Kind() string { return "attachments.fetch" }

// TenantID is the company of the file.
func (a FetchArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts gives one download per attachment while one is waiting or running.
func (FetchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: FetchMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateScheduled, rivertype.JobStateRetryable,
		}},
	}
}

func (a FetchArgs) accept() []domain.Kind {
	if a.AcceptAll {
		return nil
	}
	out := make([]domain.Kind, len(a.Accept))
	for i, k := range a.Accept {
		out[i] = domain.Kind(k)
	}
	return out
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

// Fetch inserts the download in the transaction of ctx.
func (e Enqueuer) Fetch(ctx context.Context, tenant, attachment, connection uuid.UUID, accept []domain.Kind) error {
	if e.Jobs == nil {
		return errors.New("attachments: no jobs client to enqueue the download")
	}
	args := FetchArgs{Tenant: tenant, Attachment: attachment, Connection: connection, AcceptAll: accept == nil}
	for _, k := range accept {
		args.Accept = append(args.Accept, string(k))
	}
	_, err := e.Jobs.InsertTx(ctx, args, nil)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Fetch(ctx context.Context, in app.FetchInput) error
	Sweep(ctx context.Context) (int64, error)
}

// SweepArgs is the periodic sweep (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "attachments.sweep" }

// InsertOpts keeps a failed sweep from being retried: the next one comes soon.
func (SweepArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the download and the sweep.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &fetchWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r})
}

// SweepPeriodicJob runs the sweep every SweepEvery and once when the leader starts.
func SweepPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(SweepEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type fetchWorker struct {
	river.WorkerDefaults[FetchArgs]
	r Runner
}

func (w *fetchWorker) Timeout(*river.Job[FetchArgs]) time.Duration { return FetchTimeout }

func (w *fetchWorker) Work(ctx context.Context, job *river.Job[FetchArgs]) error {
	err := w.r.Fetch(ctx, app.FetchInput{
		TenantID: job.Args.Tenant, AttachmentID: job.Args.Attachment, ConnectionID: job.Args.Connection,
		Accept: job.Args.accept(), Last: job.Attempt >= job.MaxAttempts,
	})
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r Runner
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return 10 * time.Minute }

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	_, err := w.r.Sweep(ctx)
	return err
}
