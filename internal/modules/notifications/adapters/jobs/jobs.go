// Package jobs adapts the notifications jobs to River (spec 0030): the fan-out of an event,
// the delayed email, the browser push and the daily retention.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/notifications/app"
	"github.com/Olmedo1996/omni/internal/modules/notifications/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// SweepEvery is how often the retention runs.
const SweepEvery = 24 * time.Hour

// waiting are the states in which a unique job blocks a duplicate.
var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// FanoutArgs is one event to turn into notices. Ids and positions only, never text.
type FanoutArgs struct {
	Tenant         uuid.UUID   `json:"tenant_id" river:"unique"`
	EventKind      string      `json:"kind"`
	ConversationID uuid.UUID   `json:"conversation_id"`
	EventID        uuid.UUID   `json:"event_id" river:"unique"`
	ActorType      string      `json:"actor_type"`
	ActorID        *uuid.UUID  `json:"actor_id,omitempty"`
	TargetID       *uuid.UUID  `json:"target_id,omitempty"`
	Seq            int64       `json:"seq,omitempty"`
	Note           bool        `json:"note,omitempty"`
	Mentions       []uuid.UUID `json:"mentions,omitempty"`
	At             time.Time   `json:"at"`
}

var _ jobs.TenantArgs = FanoutArgs{}

// Kind is the job kind.
func (FanoutArgs) Kind() string { return "notifications.fanout" }

// TenantID is the company of the event.
func (a FanoutArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one fan-out per event while one waits.
func (FanoutArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueNotifications, MaxAttempts: 8,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

func (a FanoutArgs) event() domain.Event {
	return domain.Event{
		Kind: a.EventKind, ConversationID: a.ConversationID, EventID: a.EventID, ActorType: a.ActorType, ActorID: a.ActorID,
		TargetID: a.TargetID, Seq: a.Seq, Note: a.Note, Mentions: a.Mentions, At: a.At,
	}
}

// EmailArgs is the email of one unread period of a notice (§5.8).
type EmailArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Notification uuid.UUID `json:"notification_id" river:"unique"`
	UnreadSince  time.Time `json:"unread_since" river:"unique"`
}

var _ jobs.TenantArgs = EmailArgs{}

// Kind is the job kind.
func (EmailArgs) Kind() string { return "notifications.email" }

// TenantID is the company of the notice.
func (a EmailArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts puts it on the email queue, one per unread period; a claimed email is never
// retried.
func (EmailArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: 5,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// PushArgs is the push of one event of a notice (§5.9).
type PushArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Notification uuid.UUID `json:"notification_id" river:"unique"`
	Event        uuid.UUID `json:"event_id" river:"unique"`
}

var _ jobs.TenantArgs = PushArgs{}

// Kind is the job kind.
func (PushArgs) Kind() string { return "notifications.push" }

// TenantID is the company of the notice.
func (a PushArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts gives few retries: a push is worth little late.
func (PushArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueNotifications, MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("notifications: no jobs client")

// Fanout inserts the fan-out of an event in the transaction of ctx.
func (e Enqueuer) Fanout(ctx context.Context, tenant uuid.UUID, ev domain.Event) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, FanoutArgs{
		Tenant: tenant, EventKind: ev.Kind, ConversationID: ev.ConversationID, EventID: ev.EventID, ActorType: ev.ActorType,
		ActorID: ev.ActorID, TargetID: ev.TargetID, Seq: ev.Seq, Note: ev.Note, Mentions: ev.Mentions, At: ev.At,
	}, nil)
	return err
}

// Email inserts the delayed email of a notice.
func (e Enqueuer) Email(ctx context.Context, tenant, notification uuid.UUID, unreadSince time.Time, delay time.Duration) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	opts := EmailArgs{}.InsertOpts()
	opts.ScheduledAt = time.Now().Add(delay)
	_, err := e.Jobs.InsertTx(ctx, EmailArgs{Tenant: tenant, Notification: notification, UnreadSince: unreadSince.UTC()}, &opts)
	return err
}

// Push inserts the push of an event of a notice.
func (e Enqueuer) Push(ctx context.Context, tenant, notification, event uuid.UUID) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, PushArgs{Tenant: tenant, Notification: notification, Event: event}, nil)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Fanout(ctx context.Context, tenant uuid.UUID, e domain.Event) error
	SendEmail(ctx context.Context, tenant, id uuid.UUID) error
	SendPush(ctx context.Context, tenant, id uuid.UUID) error
	Sweep(ctx context.Context) (int64, error)
	FireReminders(ctx context.Context) (int, error)
}

// RemindersEvery is how often the reminders whose time came are turned into notices
// (spec 0052 §6): a reminder rings at most this late.
const RemindersEvery = 30 * time.Second

// RemindersArgs fires the reminders whose time came (global: it visits each company).
type RemindersArgs struct{}

// Kind is the job kind.
func (RemindersArgs) Kind() string { return "notifications.reminders" }

// InsertOpts says a failed run is not retried: the next one comes in RemindersEvery.
func (RemindersArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// RemindersPeriodicJob runs the reminders every RemindersEvery.
func RemindersPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(RemindersEvery),
		func() (river.JobArgs, *river.InsertOpts) { return RemindersArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type remindersWorker struct {
	river.WorkerDefaults[RemindersArgs]
	r Runner
}

func (w *remindersWorker) Timeout(*river.Job[RemindersArgs]) time.Duration { return 2 * time.Minute }

func (w *remindersWorker) Work(ctx context.Context, _ *river.Job[RemindersArgs]) error {
	_, err := w.r.FireReminders(ctx)
	return err
}

// SweepArgs is the daily retention (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "notifications.sweep" }

// InsertOpts keeps a failed retention from being retried: the next one comes tomorrow.
func (SweepArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &fanoutWorker{r: r})
	jobs.AddWorker(ws, &emailWorker{r: r})
	jobs.AddWorker(ws, &pushWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r})
	jobs.AddWorker(ws, &remindersWorker{r: r})
}

// SweepPeriodicJob runs the retention every SweepEvery and once when the leader starts.
func SweepPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(SweepEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

func cancelMismatch(err error) error {
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

type fanoutWorker struct {
	river.WorkerDefaults[FanoutArgs]
	r Runner
}

func (w *fanoutWorker) Work(ctx context.Context, job *river.Job[FanoutArgs]) error {
	return cancelMismatch(w.r.Fanout(ctx, job.Args.Tenant, job.Args.event()))
}

type emailWorker struct {
	river.WorkerDefaults[EmailArgs]
	r Runner
}

func (w *emailWorker) Work(ctx context.Context, job *river.Job[EmailArgs]) error {
	return cancelMismatch(w.r.SendEmail(ctx, job.Args.Tenant, job.Args.Notification))
}

type pushWorker struct {
	river.WorkerDefaults[PushArgs]
	r Runner
}

func (w *pushWorker) Timeout(*river.Job[PushArgs]) time.Duration { return time.Minute }

func (w *pushWorker) Work(ctx context.Context, job *river.Job[PushArgs]) error {
	return cancelMismatch(w.r.SendPush(ctx, job.Args.Tenant, job.Args.Notification))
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
