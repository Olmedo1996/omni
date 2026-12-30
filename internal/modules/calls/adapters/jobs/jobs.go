// Package jobs adapts calls (spec 0069) to River: what WhatsApp is told about a call outside
// any transaction, the missed-call message, the joining of a recording, and the periodic sweep.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/calls/app"
	"github.com/Olmedo1996/omni/internal/modules/calls/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// ErrTenantMismatch is a job whose company is not the one it was queued in.
var ErrTenantMismatch = errors.New("calls: job of another company")

// ProviderActionArgs rejects or ends a call at WhatsApp: ids and the action only.
type ProviderActionArgs struct {
	Tenant uuid.UUID `json:"tenant_id" river:"unique"`
	Call   uuid.UUID `json:"call_id" river:"unique"`
	Action string    `json:"action" river:"unique"`
}

var _ jobs.TenantArgs = ProviderActionArgs{}

// Kind is the job kind.
func (ProviderActionArgs) Kind() string { return "calls.provider_action" }

// TenantID is the company of the call.
func (a ProviderActionArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts runs it once per call and action, with a few quick tries (a call is short).
func (ProviderActionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// MissedMessageArgs sends the inbox's missed-call message of a call.
type MissedMessageArgs struct {
	Tenant uuid.UUID `json:"tenant_id" river:"unique"`
	Call   uuid.UUID `json:"call_id" river:"unique"`
}

var _ jobs.TenantArgs = MissedMessageArgs{}

// Kind is the job kind.
func (MissedMessageArgs) Kind() string { return "calls.missed_message" }

// TenantID is the company of the call.
func (a MissedMessageArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts runs it once per call.
func (MissedMessageArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 10, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// RecordingArgs joins the parts of a call's recording into one audio (spec 0069 part 3).
type RecordingArgs struct {
	Tenant uuid.UUID `json:"tenant_id" river:"unique"`
	Call   uuid.UUID `json:"call_id" river:"unique"`
}

var _ jobs.TenantArgs = RecordingArgs{}

// Kind is the job kind.
func (RecordingArgs) Kind() string { return "calls.recording" }

// TenantID is the company of the call.
func (a RecordingArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts runs it once per call.
func (RecordingArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 10, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// SweepArgs is the periodic sweep (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "calls.sweep" }

// InsertOpts keeps a sweep that is still waiting from being repeated.
func (SweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1, UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning, rivertype.JobStateScheduled,
	}}}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

func (e Enqueuer) insert(ctx context.Context, args river.JobArgs) error {
	if e.Jobs == nil {
		return errors.New("calls: no jobs client")
	}
	_, err := e.Jobs.InsertTx(ctx, args, nil)
	return err
}

// ProviderAction implements app.Enqueuer.
func (e Enqueuer) ProviderAction(ctx context.Context, tenant, call uuid.UUID, action string) error {
	return e.insert(ctx, ProviderActionArgs{Tenant: tenant, Call: call, Action: action})
}

// MissedMessage implements app.Enqueuer.
func (e Enqueuer) MissedMessage(ctx context.Context, tenant, call uuid.UUID) error {
	return e.insert(ctx, MissedMessageArgs{Tenant: tenant, Call: call})
}

// Recording implements app.Enqueuer.
func (e Enqueuer) Recording(ctx context.Context, tenant, call uuid.UUID) error {
	return e.insert(ctx, RecordingArgs{Tenant: tenant, Call: call})
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	RunProviderAction(ctx context.Context, tenant, call uuid.UUID, action string) error
	SendMissedMessage(ctx context.Context, tenant, call uuid.UUID) error
	JoinRecording(ctx context.Context, tenant, call uuid.UUID) error
	Sweep(ctx context.Context) error
}

// AddWorkers registers the workers.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &actionWorker{r: r})
	jobs.AddWorker(ws, &missedWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r})
	jobs.AddWorker(ws, &recordingWorker{r: r})
}

// SweepPeriodicJob runs the sweep every domain.SweepEvery.
func SweepPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(domain.SweepEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil }, &river.PeriodicJobOpts{RunOnStart: true})
}

// sameTenant refuses a job whose arguments name another company than the one it runs in.
func sameTenant(ctx context.Context, tenant uuid.UUID) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != tenant {
		return river.JobCancel(ErrTenantMismatch)
	}
	return nil
}

type actionWorker struct {
	river.WorkerDefaults[ProviderActionArgs]
	r Runner
}

func (w *actionWorker) Timeout(*river.Job[ProviderActionArgs]) time.Duration { return 30 * time.Second }

func (w *actionWorker) Work(ctx context.Context, job *river.Job[ProviderActionArgs]) error {
	if err := sameTenant(ctx, job.Args.Tenant); err != nil {
		return err
	}
	return w.r.RunProviderAction(ctx, job.Args.Tenant, job.Args.Call, job.Args.Action)
}

type missedWorker struct {
	river.WorkerDefaults[MissedMessageArgs]
	r Runner
}

func (w *missedWorker) Timeout(*river.Job[MissedMessageArgs]) time.Duration { return time.Minute }

func (w *missedWorker) Work(ctx context.Context, job *river.Job[MissedMessageArgs]) error {
	if err := sameTenant(ctx, job.Args.Tenant); err != nil {
		return err
	}
	return w.r.SendMissedMessage(ctx, job.Args.Tenant, job.Args.Call)
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r Runner
}

func (w *sweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return time.Minute }

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error { return w.r.Sweep(ctx) }

type recordingWorker struct {
	river.WorkerDefaults[RecordingArgs]
	r Runner
}

// A long call is a few megabytes to read, join and store.
func (w *recordingWorker) Timeout(*river.Job[RecordingArgs]) time.Duration { return 5 * time.Minute }

func (w *recordingWorker) Work(ctx context.Context, job *river.Job[RecordingArgs]) error {
	if err := sameTenant(ctx, job.Args.Tenant); err != nil {
		return err
	}
	return w.r.JoinRecording(ctx, job.Args.Tenant, job.Args.Call)
}
