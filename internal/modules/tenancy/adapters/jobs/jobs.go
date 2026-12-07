// Package jobs adapts the invitation email to River: the job args, the Enqueuer that
// inserts them in the caller's transaction and the worker.
package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/tenancy/app"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// MaxAttempts of the invitation email: with River's backoff, 8 attempts span about a day.
const MaxAttempts = 8

// pendingStates: unique while the job has not finished, so a resend after the email left
// enqueues again. River requires the first four.
var pendingStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

// SendInvitationArgs enqueue the invitation email: ids only, never the email or a token.
type SendInvitationArgs struct {
	Tenant       uuid.UUID `json:"tenant_id" river:"unique"`
	InvitationID uuid.UUID `json:"invitation_id" river:"unique"`
}

var _ jobs.TenantArgs = SendInvitationArgs{}

// Kind is the job kind.
func (SendInvitationArgs) Kind() string { return "tenancy.send_invitation" }

// TenantID is the company of the invitation (part of the uniqueness).
func (a SendInvitationArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts puts the job in the email queue, unique per invitation while pending.
func (SendInvitationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue: jobs.QueueEmail, MaxAttempts: MaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: pendingStates},
	}
}

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

// EnqueueInvitation inserts the job in the transaction of ctx. Without a jobs client it
// fails (503) instead of panicking.
func (e Enqueuer) EnqueueInvitation(ctx context.Context, tenantID, invitationID uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("tenancy: no jobs client to enqueue the invitation")
	}
	_, err := e.Jobs.InsertTx(ctx, SendInvitationArgs{Tenant: tenantID, InvitationID: invitationID}, nil)
	return err
}
