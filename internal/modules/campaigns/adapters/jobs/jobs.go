// Package jobs adapts the jobs of campaigns to River (spec 0059): the tick of every minute
// that wakes due campaigns, the advance of one campaign, the send to one recipient and the
// reply to an opt-out or opt-in word.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/campaigns/app"
	"github.com/Olmedo1996/omni/internal/modules/campaigns/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// TickEvery is how often due campaigns are woken.
const TickEvery = time.Minute

// waiting are the states in which a second job of the same args is not inserted. Running is
// among them: a tick while the advance runs adds nothing, and the next tick catches up.
var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// AdvanceArgs is the next step of one campaign. Ids only.
type AdvanceArgs struct {
	Tenant   uuid.UUID `json:"tenant_id" river:"unique"`
	Campaign uuid.UUID `json:"campaign_id" river:"unique"`
}

var _ jobs.TenantArgs = AdvanceArgs{}

// Kind is the job kind.
func (AdvanceArgs) Kind() string { return "campaigns.advance" }

// TenantID is the company of the campaign.
func (a AdvanceArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts keeps one advance per campaign waiting.
func (AdvanceArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 5,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// SendArgs is the message of a campaign to one recipient.
type SendArgs struct {
	Tenant    uuid.UUID `json:"tenant_id" river:"unique"`
	Campaign  uuid.UUID `json:"campaign_id"`
	Recipient uuid.UUID `json:"recipient_id" river:"unique"`
}

var _ jobs.TenantArgs = SendArgs{}

// Kind is the job kind.
func (SendArgs) Kind() string { return "campaigns.send" }

// TenantID is the company of the campaign.
func (a SendArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one send per recipient while one waits; a send that keeps failing is
// marked failed by the next advance after domain.SendingTimeout.
func (SendArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 4,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// ReplyArgs is the answer to an opt-out or opt-in word.
type ReplyArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Conversation uuid.UUID `json:"conversation_id"`
	Message      uuid.UUID `json:"message_id" river:"unique"`
	Consent      string    `json:"consent"`
}

var _ jobs.TenantArgs = ReplyArgs{}

// Kind is the job kind.
func (ReplyArgs) Kind() string { return "campaigns.reply" }

// TenantID is the company of the conversation.
func (a ReplyArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one reply per word heard.
func (ReplyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 5,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// TickArgs wakes due campaigns (global: it visits each company).
type TickArgs struct{}

// Kind is the job kind.
func (TickArgs) Kind() string { return "campaigns.tick" }

// InsertOpts keeps a failed tick from being retried: the next one comes in a minute.
func (TickArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("campaigns: no jobs client")

func (e Enqueuer) insert(ctx context.Context, args river.JobArgs) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, args, nil)
	return err
}

// EnqueueAdvance implements app.Enqueuer.
func (e Enqueuer) EnqueueAdvance(ctx context.Context, tenant, campaign uuid.UUID) error {
	return e.insert(ctx, AdvanceArgs{Tenant: tenant, Campaign: campaign})
}

// EnqueueSend implements app.Enqueuer.
func (e Enqueuer) EnqueueSend(ctx context.Context, tenant, campaign, recipient uuid.UUID) error {
	return e.insert(ctx, SendArgs{Tenant: tenant, Campaign: campaign, Recipient: recipient})
}

// EnqueueReply implements app.Enqueuer.
func (e Enqueuer) EnqueueReply(ctx context.Context, tenant, conversation, message uuid.UUID, consent string) error {
	return e.insert(ctx, ReplyArgs{Tenant: tenant, Conversation: conversation, Message: message, Consent: consent})
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Tick(ctx context.Context) (int, error)
	Advance(ctx context.Context, tenant, campaign uuid.UUID) error
	Send(ctx context.Context, tenant, campaign, recipient uuid.UUID) error
	Reply(ctx context.Context, tenant, conversation, message uuid.UUID, consent string) error
}

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &tickWorker{r: r})
	jobs.AddWorker(ws, &advanceWorker{r: r})
	jobs.AddWorker(ws, &sendWorker{r: r})
	jobs.AddWorker(ws, &replyWorker{r: r})
}

// TickPeriodicJob wakes due campaigns every TickEvery and once when the leader starts.
func TickPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(TickEvery),
		func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

func outcome(err error) error {
	switch {
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case errors.Is(err, domain.ErrNotFound):
		return nil
	}
	return err
}

type tickWorker struct {
	river.WorkerDefaults[TickArgs]
	r Runner
}

func (w *tickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	_, err := w.r.Tick(ctx)
	return err
}

type advanceWorker struct {
	river.WorkerDefaults[AdvanceArgs]
	r Runner
}

func (w *advanceWorker) Work(ctx context.Context, job *river.Job[AdvanceArgs]) error {
	return outcome(w.r.Advance(ctx, job.Args.Tenant, job.Args.Campaign))
}

type sendWorker struct {
	river.WorkerDefaults[SendArgs]
	r Runner
}

func (w *sendWorker) Work(ctx context.Context, job *river.Job[SendArgs]) error {
	return outcome(w.r.Send(ctx, job.Args.Tenant, job.Args.Campaign, job.Args.Recipient))
}

type replyWorker struct {
	river.WorkerDefaults[ReplyArgs]
	r Runner
}

func (w *replyWorker) Work(ctx context.Context, job *river.Job[ReplyArgs]) error {
	return outcome(w.r.Reply(ctx, job.Args.Tenant, job.Args.Conversation, job.Args.Message, job.Args.Consent))
}
