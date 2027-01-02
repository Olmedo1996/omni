// Package jobs adapts the automations jobs to River (spec 0031): the evaluation of one event
// and the daily retention of the history.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/automations/app"
	"github.com/Olmedo1996/omni/internal/modules/automations/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeEvery is how often the retention runs.
const PurgeEvery = 24 * time.Hour

// WaitsEvery is how often the due waits of rules are fired (spec 0052).
const WaitsEvery = 30 * time.Second

// AutoResolveEvery is how often idle conversations are closed (spec 0082): the close comes
// at most this late after the hours of the inbox.
const AutoResolveEvery = 15 * time.Minute

// waiting are the states in which a unique job blocks a duplicate.
var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// EvaluateArgs is one event to evaluate. Ids only, never text.
type EvaluateArgs struct {
	Tenant         uuid.UUID  `json:"tenant_id" river:"unique"`
	Event          string     `json:"event"`
	ConversationID uuid.UUID  `json:"conversation_id"`
	EventID        uuid.UUID  `json:"event_id" river:"unique"`
	MessageID      *uuid.UUID `json:"message_id,omitempty"`
	OriginRule     *uuid.UUID `json:"origin_rule,omitempty"`
	Depth          int        `json:"depth,omitempty"`
	// SLATarget is the missed target of an sla_missed event (spec 0034).
	SLATarget string `json:"sla_target,omitempty"`
	// CSATRating is the rating of a csat_received event (spec 0042).
	CSATRating int `json:"csat_rating,omitempty"`
	// DealStageID is the stage a deal moved to (spec 0077).
	DealStageID *uuid.UUID `json:"deal_stage_id,omitempty"`
}

var _ jobs.TenantArgs = EvaluateArgs{}

// Kind is the job kind.
func (EvaluateArgs) Kind() string { return "automations.evaluate" }

// TenantID is the company of the event.
func (a EvaluateArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one evaluation per event while one waits.
func (EvaluateArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 8,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

func (a EvaluateArgs) trigger() app.Trigger {
	return app.Trigger{
		TenantID: a.Tenant, Event: domain.Event(a.Event), ConversationID: a.ConversationID, EventID: a.EventID,
		MessageID: a.MessageID, OriginRule: a.OriginRule, Depth: a.Depth, SLATarget: a.SLATarget, CSATRating: a.CSATRating,
		DealStageID: a.DealStageID,
	}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("automations: no jobs client")

// EnqueueEvaluate inserts the evaluation of an event in the transaction of ctx.
func (e Enqueuer) EnqueueEvaluate(ctx context.Context, t app.Trigger) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, EvaluateArgs{
		Tenant: t.TenantID, Event: string(t.Event), ConversationID: t.ConversationID, EventID: t.EventID,
		MessageID: t.MessageID, OriginRule: t.OriginRule, Depth: t.Depth, SLATarget: t.SLATarget, CSATRating: t.CSATRating,
		DealStageID: t.DealStageID,
	}, nil)
	return err
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Evaluate(ctx context.Context, t app.Trigger) error
	Classify(ctx context.Context, j app.ClassifyJob) error
	Purge(ctx context.Context) (int64, error)
	FireWaits(ctx context.Context) error
	AutoResolve(ctx context.Context) error
}

// AutoResolveArgs closes the idle conversations of the inboxes that ask for it (global: it
// visits each company).
type AutoResolveArgs struct{}

// Kind is the job kind.
func (AutoResolveArgs) Kind() string { return "automations.auto_resolve" }

// InsertOpts says a failed run is not retried: the next one comes in AutoResolveEvery.
func (AutoResolveArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AutoResolvePeriodicJob closes idle conversations every AutoResolveEvery and once when the
// leader starts.
func AutoResolvePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(AutoResolveEvery),
		func() (river.JobArgs, *river.InsertOpts) { return AutoResolveArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type autoResolveWorker struct {
	river.WorkerDefaults[AutoResolveArgs]
	r Runner
}

func (w *autoResolveWorker) Work(ctx context.Context, _ *river.Job[AutoResolveArgs]) error {
	return w.r.AutoResolve(ctx)
}

// Timeout leaves room for a batch of closes per inbox and company.
func (w *autoResolveWorker) Timeout(*river.Job[AutoResolveArgs]) time.Duration {
	return 10 * time.Minute
}

// WaitsArgs fires the due waits of rules (global: it visits each company with one due).
type WaitsArgs struct{}

// Kind is the job kind.
func (WaitsArgs) Kind() string { return "automations.waits" }

// InsertOpts says a failed run is not retried: the next one comes in WaitsEvery.
func (WaitsArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// WaitsPeriodicJob fires the due waits every WaitsEvery and once when the leader starts.
func WaitsPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(WaitsEvery),
		func() (river.JobArgs, *river.InsertOpts) { return WaitsArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type waitsWorker struct {
	river.WorkerDefaults[WaitsArgs]
	r Runner
}

func (w *waitsWorker) Work(ctx context.Context, _ *river.Job[WaitsArgs]) error {
	return w.r.FireWaits(ctx)
}

// Timeout leaves room for a batch of evaluations per company.
func (w *waitsWorker) Timeout(*river.Job[WaitsArgs]) time.Duration { return 5 * time.Minute }

// PurgeArgs is the daily retention (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "automations.purge" }

// InsertOpts keeps a failed retention from being retried: the next one comes tomorrow.
func (PurgeArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner) {
	jobs.AddWorker(ws, &evaluateWorker{r: r})
	jobs.AddWorker(ws, &purgeWorker{r: r})
	jobs.AddWorker(ws, &classifyWorker{c: r})
	jobs.AddWorker(ws, &waitsWorker{r: r})
	jobs.AddWorker(ws, &autoResolveWorker{r: r})
}

// PurgePeriodicJob runs the retention every PurgeEvery and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(PurgeEvery),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

type evaluateWorker struct {
	river.WorkerDefaults[EvaluateArgs]
	r Runner
}

func (w *evaluateWorker) Work(ctx context.Context, job *river.Job[EvaluateArgs]) error {
	err := w.r.Evaluate(ctx, job.Args.trigger())
	switch {
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case errors.Is(err, domain.ErrNotFound):
		return nil // the conversation is gone or not of this company: nothing to evaluate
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

// ClassifyArgs is one AI classification of a rule's run (spec 0040). Ids only, never text.
type ClassifyArgs struct {
	Tenant         uuid.UUID `json:"tenant_id"`
	RunID          uuid.UUID `json:"run_id" river:"unique"`
	Index          int       `json:"index" river:"unique"`
	ConversationID uuid.UUID `json:"conversation_id"`
	RuleID         uuid.UUID `json:"rule_id"`
	RuleName       string    `json:"rule_name"`
	Depth          int       `json:"depth,omitempty"`
}

var _ jobs.TenantArgs = ClassifyArgs{}

// Kind is the job kind.
func (ClassifyArgs) Kind() string { return "automations.ai_classify" }

// TenantID is the company of the run.
func (a ClassifyArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per action of a run, and few retries: each attempt may call a
// paid provider.
func (ClassifyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAutomations, MaxAttempts: 3,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// EnqueueClassify inserts an AI classification in the transaction of ctx.
func (e Enqueuer) EnqueueClassify(ctx context.Context, j app.ClassifyJob) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, ClassifyArgs{
		Tenant: j.TenantID, RunID: j.RunID, Index: j.Index, ConversationID: j.ConversationID,
		RuleID: j.RuleID, RuleName: j.RuleName, Depth: j.Depth,
	}, nil)
	return err
}

type classifyWorker struct {
	river.WorkerDefaults[ClassifyArgs]
	c Runner
}

func (w *classifyWorker) Work(ctx context.Context, job *river.Job[ClassifyArgs]) error {
	a := job.Args
	err := w.c.Classify(ctx, app.ClassifyJob{
		TenantID: a.Tenant, RunID: a.RunID, Index: a.Index, ConversationID: a.ConversationID,
		RuleID: a.RuleID, RuleName: a.RuleName, Depth: a.Depth,
	})
	switch {
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case errors.Is(err, domain.ErrNotFound):
		return nil // the conversation or the run is gone
	}
	return err
}

// Timeout leaves room for the provider's own timeout (AI_TIMEOUT, at most 5 minutes).
func (w *classifyWorker) Timeout(*river.Job[ClassifyArgs]) time.Duration { return 6 * time.Minute }
