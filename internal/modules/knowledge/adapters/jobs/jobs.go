// Package jobs adapts the knowledge jobs to River (spec 0041): cutting a source into chunks,
// fetching a page, embedding the pending chunks of a company and the hourly sweep that
// queues the embedding of every company.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/knowledge/app"
	"github.com/Olmedo1996/omni/internal/modules/knowledge/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// SweepEvery is how often the sweep runs.
const SweepEvery = time.Hour

// waiting are the states in which a unique job blocks a duplicate (River requires running).
var waiting = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// IndexArgs cuts one source into chunks at its version.
type IndexArgs struct {
	Tenant  uuid.UUID `json:"tenant_id" river:"unique"`
	Source  uuid.UUID `json:"source_id" river:"unique"`
	Version int32     `json:"version" river:"unique"`
}

// Kind is the job kind.
func (IndexArgs) Kind() string { return "knowledge.index" }

// TenantID is the company of the source.
func (a IndexArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one job per version while one waits.
func (IndexArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 8, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// FetchArgs reads one page at its version.
type FetchArgs struct {
	Tenant  uuid.UUID `json:"tenant_id" river:"unique"`
	Source  uuid.UUID `json:"source_id" river:"unique"`
	Version int32     `json:"version" river:"unique"`
}

// Kind is the job kind.
func (FetchArgs) Kind() string { return "knowledge.fetch" }

// TenantID is the company of the page.
func (a FetchArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts allows one fetch per version while one waits; a page that answers with an
// error is a failure of the source, not of the job, so few retries are enough.
func (FetchArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: waiting}}
}

// EmbedArgs embeds the pending chunks of a company.
type EmbedArgs struct {
	Tenant uuid.UUID `json:"tenant_id"`
}

// Kind is the job kind.
func (EmbedArgs) Kind() string { return "knowledge.embed" }

// TenantID is the company.
func (a EmbedArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts makes an embedding job not unique, because one that is already running could miss
// the pieces added after its last batch. Jobs of a company at once take different pieces, and
// one with nothing to embed ends at once.
func (EmbedArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 5} }

// SweepArgs is the hourly sweep (global: it visits each company).
type SweepArgs struct{}

// Kind is the job kind.
func (SweepArgs) Kind() string { return "knowledge.sweep" }

// InsertOpts keeps a failed sweep from being retried: the next one comes within the hour.
func (SweepArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

var errNoJobs = errors.New("knowledge: no jobs client")

func (e Enqueuer) insert(ctx context.Context, args river.JobArgs) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, args, nil)
	return err
}

// EnqueueIndex implements app.Enqueuer.
func (e Enqueuer) EnqueueIndex(ctx context.Context, tenant, source uuid.UUID, version int32) error {
	return e.insert(ctx, IndexArgs{Tenant: tenant, Source: source, Version: version})
}

// EnqueueFetch implements app.Enqueuer.
func (e Enqueuer) EnqueueFetch(ctx context.Context, tenant, source uuid.UUID, version int32) error {
	return e.insert(ctx, FetchArgs{Tenant: tenant, Source: source, Version: version})
}

// EnqueueEmbed implements app.Enqueuer.
func (e Enqueuer) EnqueueEmbed(ctx context.Context, tenant uuid.UUID) error {
	return e.insert(ctx, EmbedArgs{Tenant: tenant})
}

// Runner is what the workers need (*app.Service).
type Runner interface {
	Index(ctx context.Context, tenant, id uuid.UUID, version int32) error
	Fetch(ctx context.Context, tenant, id uuid.UUID, version int32) error
	Embed(ctx context.Context, tenant uuid.UUID) error
	Sweep(ctx context.Context) (int, error)
	PurgeHelp(ctx context.Context) (int64, error)
}

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Runner, logger *slog.Logger) {
	jobs.AddWorker(ws, &indexWorker{r: r})
	jobs.AddWorker(ws, &fetchWorker{r: r})
	jobs.AddWorker(ws, &embedWorker{r: r})
	jobs.AddWorker(ws, &sweepWorker{r: r, logger: logger})
	jobs.AddWorker(ws, &purgeHelpWorker{r: r, logger: logger})
}

// PurgeHelpArgs is the daily cleanup of the help center (global: it visits each company): old
// addresses whose redirect ran out and stats older than 13 months.
type PurgeHelpArgs struct{}

// Kind is the job kind.
func (PurgeHelpArgs) Kind() string { return "knowledge.purge_help" }

// InsertOpts keeps a failed cleanup from being retried: the next one comes the next day.
func (PurgeHelpArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 1} }

// PurgeHelpPeriodicJob runs the cleanup every day.
func PurgeHelpPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeHelpArgs{}, nil }, nil)
}

type purgeHelpWorker struct {
	river.WorkerDefaults[PurgeHelpArgs]
	r      Runner
	logger *slog.Logger
}

func (w *purgeHelpWorker) Work(ctx context.Context, _ *river.Job[PurgeHelpArgs]) error {
	n, err := w.r.PurgeHelp(ctx)
	if err == nil && n > 0 {
		w.logger.InfoContext(ctx, "help center cleanup", slog.Int64("rows", n))
	}
	return err
}

// SweepPeriodicJob runs the sweep every SweepEvery and once when the leader starts.
func SweepPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(SweepEvery),
		func() (river.JobArgs, *river.InsertOpts) { return SweepArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

func outcome(err error) error {
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

type indexWorker struct {
	river.WorkerDefaults[IndexArgs]
	r Runner
}

func (w *indexWorker) Work(ctx context.Context, job *river.Job[IndexArgs]) error {
	return outcome(w.r.Index(ctx, job.Args.Tenant, job.Args.Source, job.Args.Version))
}

type fetchWorker struct {
	river.WorkerDefaults[FetchArgs]
	r Runner
}

// Timeout leaves room for the page's own timeout.
func (*fetchWorker) Timeout(*river.Job[FetchArgs]) time.Duration { return time.Minute }

func (w *fetchWorker) Work(ctx context.Context, job *river.Job[FetchArgs]) error {
	return outcome(w.r.Fetch(ctx, job.Args.Tenant, job.Args.Source, job.Args.Version))
}

type embedWorker struct {
	river.WorkerDefaults[EmbedArgs]
	r Runner
}

// Timeout leaves room for app.EmbedRounds calls to the provider.
func (*embedWorker) Timeout(*river.Job[EmbedArgs]) time.Duration { return 10 * time.Minute }

func (w *embedWorker) Work(ctx context.Context, job *river.Job[EmbedArgs]) error {
	return outcome(w.r.Embed(ctx, job.Args.Tenant))
}

type sweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	r      Runner
	logger *slog.Logger
}

func (w *sweepWorker) Work(ctx context.Context, _ *river.Job[SweepArgs]) error {
	n, err := w.r.Sweep(ctx)
	if err == nil && n > 0 {
		w.logger.DebugContext(ctx, "knowledge embedding sweep", slog.Int("tenants", n))
	}
	return err
}
