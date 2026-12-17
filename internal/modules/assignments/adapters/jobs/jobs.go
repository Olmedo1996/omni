// Package jobs adapts automatic assignment (spec 0027) to River: the job of one inbox and
// the periodic sweep.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/assignments/app"
	"github.com/Olmedo1996/omni/internal/modules/assignments/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// MaxAttempts of one run of the job of an inbox.
const MaxAttempts = 5

// AssignInboxArgs queue a run of automatic assignment for an inbox: ids only. Slot is set
// on a follow-up run: the second (Unix time) of the changes it covers.
type AssignInboxArgs struct {
	Tenant uuid.UUID `json:"tenant_id" river:"unique"`
	Inbox  uuid.UUID `json:"inbox_id" river:"unique"`
	Slot   int64     `json:"slot,omitempty" river:"unique"`
}

var _ jobs.TenantArgs = AssignInboxArgs{}

// Kind is the job kind.
func (AssignInboxArgs) Kind() string { return "assignments.assign_inbox" }

// TenantID is the company of the inbox.
func (a AssignInboxArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one waiting run per inbox (and per follow-up second). See AssignInbox for
// why a duplicate also queues a follow-up.
func (AssignInboxArgs) InsertOpts() river.InsertOpts {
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

// AssignInbox inserts the job in the transaction of ctx. A new job sees this change: it
// cannot start before the transaction commits. When River drops it as a duplicate of a
// run already queued or running, that run may read the queue before this transaction
// commits (River counts running jobs as duplicates too), so a follow-up run is queued for
// FollowUpDelay after the start of the current second: every change of that second shares
// it, and it cannot start until they have committed.
func (e Enqueuer) AssignInbox(ctx context.Context, tenant, inbox uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("assignments: no jobs client to enqueue the assignment")
	}
	r, err := e.Jobs.InsertTx(ctx, AssignInboxArgs{Tenant: tenant, Inbox: inbox}, nil)
	if err != nil || !r.UniqueSkippedAsDuplicate {
		return err
	}
	slot := time.Now().Unix()
	_, err = e.Jobs.InsertTx(ctx, AssignInboxArgs{Tenant: tenant, Inbox: inbox, Slot: slot},
		&river.InsertOpts{ScheduledAt: time.Unix(slot, 0).Add(FollowUpDelay)})
	return err
}

// FollowUpDelay is how long after the start of its second a follow-up run starts: longer
// than the transactions that queue it take to commit.
const FollowUpDelay = 2 * time.Second

// Runner is what the workers need (*app.Service).
type Runner interface {
	RunInbox(ctx context.Context, tenant, inbox uuid.UUID) error
	Sweep(ctx context.Context) error
}

// SweepArgs is the periodic sweep (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "assignments.sweep" }

// InsertOpts keeps a sweep that is still waiting from being repeated.
func (SweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 1}
}

// AddWorkers registers the job of an inbox and the sweep.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &assignWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r})
}

// SweepPeriodicJob runs the sweep every domain.SweepEvery and once when the leader starts.
func SweepPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(domain.SweepEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type assignWorker struct {
	river.WorkerDefaults[AssignInboxArgs]
	r Runner
}

func (w *assignWorker) Timeout(*river.Job[AssignInboxArgs]) time.Duration { return 2 * time.Minute }

func (w *assignWorker) Work(ctx context.Context, job *river.Job[AssignInboxArgs]) error {
	err := w.r.RunInbox(ctx, job.Args.Tenant, job.Args.Inbox)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r Runner
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error { return w.r.Sweep(ctx) }
