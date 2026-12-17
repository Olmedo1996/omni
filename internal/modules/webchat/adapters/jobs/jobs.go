// Package jobs adapts the jobs of the widget to River: the email notice to a visitor who
// left (spec 0028 P7) and the daily cleanup of old visitors.
package jobs

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/webchat/app"
	"github.com/Olmedo1996/omni/internal/modules/webchat/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// NoticeArgs is the email notice of a contact on a widget connection.
type NoticeArgs struct {
	Tenant     uuid.UUID `json:"tenant_id"`
	Connection uuid.UUID `json:"connection_id"`
	Contact    uuid.UUID `json:"contact_id"`
}

var _ jobs.TenantArgs = NoticeArgs{}

// Kind is the job kind.
func (NoticeArgs) Kind() string { return "webchat.notice" }

// TenantID is the company of the contact.
func (a NoticeArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts makes replies close together share one job. A reply that comes while the job
// runs needs no job of its own: the notice that run sends covers it, and the 30-minute
// limit would hold a second one anyway. A retry after a failed send finds the notice
// claimed and sends nothing, so nobody gets two. River requires the running state here.
func (NoticeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 3,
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

// Queue implements app.NoticeQueue.
type Queue struct{ Jobs Inserter }

var _ app.NoticeQueue = Queue{}

// Enqueue inserts the notice job, to run at at, in the transaction of ctx.
func (q Queue) Enqueue(ctx context.Context, n app.Notice, at time.Time) error {
	if q.Jobs == nil {
		return errors.New("webchat: no jobs client to enqueue the notice")
	}
	_, err := q.Jobs.InsertTx(ctx, NoticeArgs{Tenant: n.TenantID, Connection: n.ConnectionID, Contact: n.ContactID},
		&river.InsertOpts{ScheduledAt: at})
	return err
}

// Service is what the workers need (*app.Service).
type Service interface {
	SendNotice(ctx context.Context, n app.Notice) error
	PurgeStale(ctx context.Context) (int64, error)
}

type noticeWorker struct {
	river.WorkerDefaults[NoticeArgs]
	svc Service
}

func (w *noticeWorker) Work(ctx context.Context, j *river.Job[NoticeArgs]) error {
	err := w.svc.SendNotice(ctx, app.Notice{TenantID: j.Args.Tenant, ConnectionID: j.Args.Connection, ContactID: j.Args.Contact})
	if errors.Is(err, domain.ErrJobTenantMismatch) {
		return river.JobCancel(err)
	}
	return err
}

// PurgeArgs is the daily cleanup of old visitors (global: it visits each company).
type PurgeArgs struct{}

// Kind is the job kind.
func (PurgeArgs) Kind() string { return "webchat.purge_visitors" }

type purgeWorker struct {
	river.WorkerDefaults[PurgeArgs]
	svc    Service
	logger *slog.Logger
}

func (w *purgeWorker) Work(ctx context.Context, _ *river.Job[PurgeArgs]) error {
	n, err := w.svc.PurgeStale(ctx)
	if err != nil {
		return err
	}
	w.logger.InfoContext(ctx, "widget visitors purged", slog.Int64("deleted", n))
	return nil
}

// AddWorkers registers the notice and cleanup workers.
func AddWorkers(ws *jobs.Workers, svc Service, logger *slog.Logger) {
	jobs.AddWorker(ws, &noticeWorker{svc: svc})
	jobs.AddWorker(ws, &purgeWorker{svc: svc, logger: logger})
}

// PurgePeriodicJob runs the cleanup every 24 hours and once when the leader starts.
func PurgePeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour),
		func() (river.JobArgs, *river.InsertOpts) { return PurgeArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}
