// Package jobs adapts the AI jobs to River: the daily purges of old usage and copilot chats
// and the assistant's replies to customers (spec 0048).
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/ai/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeArgs is the daily purge of old AI usage older than 13 months (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "ai.purge_usage" }

// Purger is the purge use case (*app.Service).
type Purger interface {
	PurgeUsage(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.p.PurgeUsage(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "AI usage older than 13 months purged", slog.Int64("deleted", n))
	return nil
}

// AddPurgeWorker registers the purge worker.
func AddPurgeWorker(ws *jobs.Workers, p Purger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeWorker{p: p, logger: logger})
}

// PurgePeriodicJob runs the purge every 24 hours and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// PurgeCopilotArgs is the daily purge of copilot chats older than 30 days (global: it visits
// each company).
type PurgeCopilotArgs struct{}

// Kind is the job kind.
func (PurgeCopilotArgs) Kind() string { return "ai.purge_copilot" }

// CopilotPurger is the purge use case of the copilot chats (*app.Service).
type CopilotPurger interface {
	PurgeCopilot(ctx context.Context) (int64, error)
}

type purgeCopilotWorker struct {
	river.WorkerDefaults[PurgeCopilotArgs]
	p      CopilotPurger
	logger *slog.Logger
}

func (w *purgeCopilotWorker) Work(ctx context.Context, _ *river.Job[PurgeCopilotArgs]) error {
	n, err := w.p.PurgeCopilot(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "copilot chats older than 30 days purged", slog.Int64("deleted", n))
	return nil
}

// AddPurgeCopilotWorker registers the purge worker of the copilot chats.
func AddPurgeCopilotWorker(ws *jobs.Workers, p CopilotPurger, logger *slog.Logger) {
	jobs.AddWorker(ws, &purgeCopilotWorker{p: p, logger: logger})
}

// PurgeCopilotPeriodicJob runs the purge of the copilot chats every 24 hours and once when the
// leader starts.
func PurgeCopilotPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeCopilotArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// AssistantDelay gives the contact a moment to finish a thought sent in several messages.
const AssistantDelay = 3 * time.Second

// AssistantArgs is the assistant's reply to the contact's messages up to Seq (spec 0048).
type AssistantArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Conversation uuid.UUID `json:"conversation_id" river:"unique"`
	Seq          int64     `json:"seq" river:"unique"`
}

// Kind is the job kind.
func (AssistantArgs) Kind() string { return "ai.assistant_reply" }

// TenantID is the company of the conversation.
func (a AssistantArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per message of the contact; a job that finds the message
// already answered (another job answered it with later ones) ends at once.
func (AssistantArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 4, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateScheduled, rivertype.JobStateRetryable, rivertype.JobStateCompleted,
	}}}
}

// Inserter queues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// AssistantEnqueuer queues the assistant's replies (app.AssistantJobs).
type AssistantEnqueuer struct {
	Jobs  Inserter
	Clock interface{ Now() time.Time }
}

// EnqueueAssistantReply queues the reply a moment later, in the transaction of ctx.
func (e AssistantEnqueuer) EnqueueAssistantReply(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error {
	_, err := e.Jobs.InsertTx(ctx, AssistantArgs{Tenant: tenant, Conversation: conversation, Seq: seq},
		&river.InsertOpts{ScheduledAt: e.Clock.Now().Add(AssistantDelay)})
	return err
}

// AssistantReadingPoll is how often the assistant looks again at a voice note being read.
const AssistantReadingPoll = 5 * time.Second

// AssistantRunner is the reply use case (*app.Service).
type AssistantRunner interface {
	AssistantTurn(ctx context.Context, tenant, conversation uuid.UUID) error
}

type assistantWorker struct {
	river.WorkerDefaults[AssistantArgs]
	r AssistantRunner
}

// Timeout leaves room for the provider's own timeout and the knowledge search.
func (*assistantWorker) Timeout(*river.Job[AssistantArgs]) time.Duration { return 2 * time.Minute }

func (w *assistantWorker) Work(ctx context.Context, job *river.Job[AssistantArgs]) error {
	err := w.r.AssistantTurn(ctx, job.Args.Tenant, job.Args.Conversation)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	if errors.Is(err, domain.ErrAssistantWait) {
		return river.JobSnooze(AssistantReadingPoll)
	}
	return err
}

// AddAssistantWorker registers the assistant's reply worker.
func AddAssistantWorker(ws *jobs.Workers, r AssistantRunner) {
	jobs.AddWorker(ws, &assistantWorker{r: r})
}

// ReadArgs is one attempt at what the AI reads from a file (spec 0054).
type ReadArgs struct {
	Tenant  uuid.UUID `json:"tenant_id" river:"unique"`
	Reading uuid.UUID `json:"reading_id" river:"unique"`
}

// Kind is the job kind.
func (ReadArgs) Kind() string { return "ai.read_file" }

// TenantID is the company of the file.
func (a ReadArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts asks River for no uniqueness: a job is queued only when the reading turns
// pending (QueueReading returns no row otherwise), and a reading asked again after it failed
// must queue a new job even while River has not yet recorded the last one as done. Two jobs
// of one reading never both read it: the claim takes it once. Each attempt is one of the
// reading's own attempts.
func (ReadArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: domain.ReadingAttempts + 1}
}

// ReadingEnqueuer queues the readings (app.ReadingJobs).
type ReadingEnqueuer struct{ Jobs Inserter }

// EnqueueReading queues the reading, in the transaction of ctx.
func (e ReadingEnqueuer) EnqueueReading(ctx context.Context, tenant, reading uuid.UUID) error {
	_, err := e.Jobs.InsertTx(ctx, ReadArgs{Tenant: tenant, Reading: reading}, nil)
	return err
}

// Reader is the reading use case (*app.Service).
type Reader interface {
	Read(ctx context.Context, tenant, reading uuid.UUID) error
}

type readWorker struct {
	river.WorkerDefaults[ReadArgs]
	r Reader
}

// Timeout leaves room for the upload of the audio and the provider's own timeout.
func (*readWorker) Timeout(*river.Job[ReadArgs]) time.Duration { return 5 * time.Minute }

func (w *readWorker) Work(ctx context.Context, job *river.Job[ReadArgs]) error {
	err := w.r.Read(ctx, job.Args.Tenant, job.Args.Reading)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// AddReadWorker registers the worker of the readings.
func AddReadWorker(ws *jobs.Workers, r Reader) {
	jobs.AddWorker(ws, &readWorker{r: r})
}

// ToneDelay gathers the messages a contact sends in a row into one reading (spec 0058 §5.4).
// Tests shorten it.
var ToneDelay = 20 * time.Second

// ToneArgs reads the tone of a conversation after the contact's message Seq (spec 0058).
type ToneArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Conversation uuid.UUID `json:"conversation_id" river:"unique"`
	Seq          int64     `json:"seq" river:"unique"`
}

// Kind is the job kind.
func (ToneArgs) Kind() string { return "ai.tone" }

// TenantID is the company of the conversation.
func (a ToneArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per message; a message delivered twice queues one.
func (ToneArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateScheduled, rivertype.JobStateRetryable, rivertype.JobStateCompleted,
	}}}
}

// ToneEnqueuer queues the tone readings (app.ToneJobs).
type ToneEnqueuer struct {
	Jobs  Inserter
	Clock interface{ Now() time.Time }
}

// EnqueueTone queues the reading a moment later, in the transaction of ctx.
func (e ToneEnqueuer) EnqueueTone(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error {
	_, err := e.Jobs.InsertTx(ctx, ToneArgs{Tenant: tenant, Conversation: conversation, Seq: seq},
		&river.InsertOpts{ScheduledAt: e.Clock.Now().Add(ToneDelay)})
	return err
}

// ToneRunner is the tone use case (*app.Service).
type ToneRunner interface {
	ReadTone(ctx context.Context, tenant, conversation uuid.UUID, seq int64) error
}

type toneWorker struct {
	river.WorkerDefaults[ToneArgs]
	r ToneRunner
}

// Timeout leaves room for the provider's own timeout.
func (*toneWorker) Timeout(*river.Job[ToneArgs]) time.Duration { return time.Minute }

func (w *toneWorker) Work(ctx context.Context, job *river.Job[ToneArgs]) error {
	err := w.r.ReadTone(ctx, job.Args.Tenant, job.Args.Conversation, job.Args.Seq)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// AddToneWorker registers the tone worker.
func AddToneWorker(ws *jobs.Workers, r ToneRunner) {
	jobs.AddWorker(ws, &toneWorker{r: r})
}

// MemoryDelay lets a reopening right after a resolution land before the AI reads the
// conversation (spec 0064). Tests shorten it.
var MemoryDelay = 30 * time.Second

// MemoryArgs saves what the AI remembers of the contact of a conversation resolved by the
// event Event (spec 0064).
type MemoryArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	Conversation uuid.UUID `json:"conversation_id" river:"unique"`
	Event        uuid.UUID `json:"event_id" river:"unique"`
}

// Kind is the job kind.
func (MemoryArgs) Kind() string { return "ai.capture_memories" }

// TenantID is the company of the conversation.
func (a MemoryArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per resolution.
func (MemoryArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateScheduled, rivertype.JobStateRetryable, rivertype.JobStateCompleted,
	}}}
}

// MemoryEnqueuer queues the memory jobs (app.MemoryJobs).
type MemoryEnqueuer struct {
	Jobs  Inserter
	Clock interface{ Now() time.Time }
}

// EnqueueMemories queues the job a moment later, in the transaction of ctx.
func (e MemoryEnqueuer) EnqueueMemories(ctx context.Context, tenant, conversation, event uuid.UUID) error {
	_, err := e.Jobs.InsertTx(ctx, MemoryArgs{Tenant: tenant, Conversation: conversation, Event: event},
		&river.InsertOpts{ScheduledAt: e.Clock.Now().Add(MemoryDelay)})
	return err
}

// MemoryRunner is the memory use case (*app.Service).
type MemoryRunner interface {
	CaptureMemories(ctx context.Context, tenant, conversation, event uuid.UUID) error
}

type memoryWorker struct {
	river.WorkerDefaults[MemoryArgs]
	r MemoryRunner
}

// Timeout leaves room for the provider's own timeout.
func (*memoryWorker) Timeout(*river.Job[MemoryArgs]) time.Duration { return time.Minute }

func (w *memoryWorker) Work(ctx context.Context, job *river.Job[MemoryArgs]) error {
	err := w.r.CaptureMemories(ctx, job.Args.Tenant, job.Args.Conversation, job.Args.Event)
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// AddMemoryWorker registers the memory worker.
func AddMemoryWorker(ws *jobs.Workers, r MemoryRunner) {
	jobs.AddWorker(ws, &memoryWorker{r: r})
}
