// Package jobs adapts the history review of spec 0066 §4.6 to River.
package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// Budget is how long one run of the job reviews before it hands over to the next run, well
// inside the job timeout.
const Budget = 30 * time.Second

// ReviewArgs is the run of one history review.
type ReviewArgs struct {
	Tenant uuid.UUID `json:"tenant_id"`
	Review uuid.UUID `json:"review_id"`
}

var _ jobs.TenantArgs = ReviewArgs{}

// Kind is the job kind.
func (ReviewArgs) Kind() string { return "privacy.history_review" }

// TenantID is the company of the review.
func (a ReviewArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts retries a failed batch a few times; the review goes on from its cursor.
func (ReviewArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 10} }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.ReviewEnqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.ReviewEnqueuer = Enqueuer{}

var errNoJobs = errors.New("privacy: no jobs client")

// EnqueueReview inserts the run in the transaction of ctx.
func (e Enqueuer) EnqueueReview(ctx context.Context, tenant, review uuid.UUID) error {
	if e.Jobs == nil {
		return errNoJobs
	}
	_, err := e.Jobs.InsertTx(ctx, ReviewArgs{Tenant: tenant, Review: review}, nil)
	return err
}

// Reviewer is what the worker needs (*app.Service).
type Reviewer interface {
	RunReview(ctx context.Context, tenant, id uuid.UUID, budget time.Duration) (bool, error)
}

type reviewWorker struct {
	river.WorkerDefaults[ReviewArgs]
	r Reviewer
}

func (w *reviewWorker) Work(ctx context.Context, job *river.Job[ReviewArgs]) error {
	done, err := w.r.RunReview(ctx, job.Args.Tenant, job.Args.Review, Budget)
	switch {
	case errors.Is(err, app.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case err != nil:
		return err
	case !done:
		return river.JobSnooze(time.Second)
	}
	return nil
}

// AddWorkers registers the workers of the module.
func AddWorkers(ws *jobs.Workers, r Reviewer) { jobs.AddWorker(ws, &reviewWorker{r: r}) }
