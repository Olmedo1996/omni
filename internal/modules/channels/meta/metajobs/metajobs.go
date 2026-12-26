// Package metajobs adapts the background work of the Messenger and Instagram channels to
// River (spec 0051): reading a new contact's name from Meta, outside the webhook and the
// receipt's transaction.
package metajobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/platform/jobs"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
)

// Profile job limits: three retries with River's growing wait (spec 0051 §4).
const (
	ProfileMaxAttempts = 4
	ProfileTimeout     = time.Minute
)

// ProfileArgs queue the reading of one contact's profile.
type ProfileArgs struct {
	Tenant     uuid.UUID `json:"tenant_id" river:"unique"`
	Connection uuid.UUID `json:"connection_id" river:"unique"`
	// Ref is the contact's id at Meta (PSID or IGSID).
	Ref string `json:"ref" river:"unique"`
}

var _ jobs.TenantArgs = ProfileArgs{}

// Kind is the job kind.
func (ProfileArgs) Kind() string { return "meta.profile" }

// TenantID is the company of the contact.
func (a ProfileArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts gives one reading per contact while one is waiting or running.
func (ProfileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: ProfileMaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateScheduled, rivertype.JobStateRetryable,
		}},
	}
}

// Profiles fills the name of a contact from Meta. It returns nil when there is nothing
// to do or nothing more can be done (the person does not share it), and an error to retry.
type Profiles interface {
	FillProfile(ctx context.Context, connection uuid.UUID, ref string) error
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Queue inserts the reading of a contact's profile in the transaction of ctx.
func Queue(ctx context.Context, j Inserter, connection uuid.UUID, ref string) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	_, err := j.InsertTx(ctx, ProfileArgs{Tenant: tenant, Connection: connection, Ref: ref}, nil)
	return err
}

// ErrTenantMismatch says the job's company is not the one of its context.
var ErrTenantMismatch = errors.New("metajobs: job tenant does not match its context")

type profileWorker struct {
	river.WorkerDefaults[ProfileArgs]
	p Profiles
}

func (profileWorker) Timeout(*river.Job[ProfileArgs]) time.Duration { return ProfileTimeout }

func (w profileWorker) Work(ctx context.Context, job *river.Job[ProfileArgs]) error {
	if got, ok := ptenancy.TenantID(ctx); !ok || got != job.Args.Tenant {
		return river.JobCancel(ErrTenantMismatch)
	}
	return w.p.FillProfile(ctx, job.Args.Connection, job.Args.Ref)
}

// AddWorkers registers the workers of the channels.
func AddWorkers(ws *jobs.Workers, p Profiles) {
	jobs.AddWorker[ProfileArgs](ws, profileWorker{p: p})
}
