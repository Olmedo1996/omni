// Package jobs adapts the daily purge of merge undo data (spec 0037) and the merges omni
// makes on its own (spec 0065) to River.
package jobs

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// PurgeArgs is the daily purge of merge undo data (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "contacts.purge_merge_undo" }

// Purger is the purge use case.
type Purger interface {
	PurgeMergeUndo(ctx context.Context) (int64, error)
}

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	p      Purger
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.p.PurgeMergeUndo(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "contact merge undo data purged", slog.Int64("merges", n))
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

// AutoMergeArgs is the merge omni makes of one pair on its own (spec 0065 §4.4). Ids only.
type AutoMergeArgs struct {
	Tenant    uuid.UUID `json:"tenant_id"`
	Duplicate uuid.UUID `json:"duplicate_id"`
}

var _ jobs.TenantArgs = AutoMergeArgs{}

// Kind is the job kind.
func (AutoMergeArgs) Kind() string { return "contacts.auto_merge" }

// TenantID is the company of the pair.
func (a AutoMergeArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts makes one job per pair at a time.
func (AutoMergeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// AutoMergeEnqueuer implements app.AutoMergeEnqueuer.
type AutoMergeEnqueuer struct{ Jobs Inserter }

// EnqueueAutoMerge inserts the merge of a pair in the transaction of ctx.
func (e AutoMergeEnqueuer) EnqueueAutoMerge(ctx context.Context, tenant, duplicate uuid.UUID) error {
	_, err := e.Jobs.InsertTx(ctx, AutoMergeArgs{Tenant: tenant, Duplicate: duplicate}, nil)
	return err
}

// AutoMerger is the merge use case.
type AutoMerger interface {
	AutoMerge(ctx context.Context, duplicate uuid.UUID) error
}

type autoMergeWorker struct {
	river.WorkerDefaults[AutoMergeArgs]
	m AutoMerger
}

func (w *autoMergeWorker) Work(ctx context.Context, job *river.Job[AutoMergeArgs]) error {
	return w.m.AutoMerge(ctx, job.Args.Duplicate)
}

// AddAutoMergeWorker registers the worker of automatic merges.
func AddAutoMergeWorker(ws *jobs.Workers, m AutoMerger) {
	jobs.AddWorker(ws, &autoMergeWorker{m: m})
}
