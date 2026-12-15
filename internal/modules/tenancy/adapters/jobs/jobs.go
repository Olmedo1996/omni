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

// Sender is the invitation email use case as the worker needs it (*app.Service).
type Sender interface {
	SendInvitation(ctx context.Context, tenantID, invitationID uuid.UUID) error
}

type invitationWorker struct {
	river.WorkerDefaults[SendInvitationArgs]
	s Sender
}

// Work sends the email. The jobs middleware put the company of the job's metadata in
// ctx; if it does not match the args the job is cancelled (no retries).
func (w *invitationWorker) Work(ctx context.Context, job *river.Job[SendInvitationArgs]) error {
	err := w.s.SendInvitation(ctx, job.Args.Tenant, job.Args.InvitationID)
	switch {
	case errors.Is(err, app.ErrNothingToSend):
		return nil
	case errors.Is(err, app.ErrJobTenantMismatch):
		return river.JobCancel(err)
	}
	return err
}

// AddWorkers registers the invitation and health alert email workers.
func AddWorkers(ws *jobs.Workers, s interface {
	Sender
	HealthSender
}) {
	jobs.AddWorker(ws, &invitationWorker{s: s})
	jobs.AddWorker(ws, &healthAlertWorker{s: s})
}

// SendHealthAlertArgs enqueue one health alert email for one administrator (spec 0023): ids,
// the inbox name and fixed reason codes, never an address or provider text.
type SendHealthAlertArgs struct {
	Tenant    uuid.UUID `json:"tenant_id"`
	UserID    uuid.UUID `json:"user_id"`
	InboxID   uuid.UUID `json:"inbox_id"`
	InboxName string    `json:"inbox_name"`
	Alert     string    `json:"alert"`
	Reasons   []string  `json:"reasons,omitempty"`
}

var _ jobs.TenantArgs = SendHealthAlertArgs{}

// Kind is the job kind.
func (SendHealthAlertArgs) Kind() string { return "tenancy.send_health_alert" }

// TenantID is the company of the alert.
func (a SendHealthAlertArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts puts the job in the email queue.
func (SendHealthAlertArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueEmail, MaxAttempts: MaxAttempts}
}

// EnqueueHealthAlert inserts the health alert email of one administrator in the
// transaction of ctx.
func (e Enqueuer) EnqueueHealthAlert(ctx context.Context, tenantID, userID uuid.UUID, a app.HealthAlert) error {
	if e.Jobs == nil {
		return errors.New("tenancy: no jobs client to enqueue the health alert")
	}
	_, err := e.Jobs.InsertTx(ctx, SendHealthAlertArgs{
		Tenant: tenantID, UserID: userID, InboxID: a.InboxID, InboxName: a.InboxName, Alert: a.Kind, Reasons: a.Reasons,
	}, nil)
	return err
}

// HealthSender is the health alert email use case (*app.Service).
type HealthSender interface {
	SendHealthAlert(ctx context.Context, tenantID, userID uuid.UUID, a app.HealthAlert) error
}

type healthAlertWorker struct {
	river.WorkerDefaults[SendHealthAlertArgs]
	s HealthSender
}

// Work sends the email; a job whose company does not match its args is cancelled.
func (w *healthAlertWorker) Work(ctx context.Context, job *river.Job[SendHealthAlertArgs]) error {
	a := job.Args
	err := w.s.SendHealthAlert(ctx, a.Tenant, a.UserID, app.HealthAlert{
		InboxID: a.InboxID, InboxName: a.InboxName, Kind: a.Alert, Reasons: a.Reasons,
	})
	switch {
	case errors.Is(err, app.ErrNothingToSend):
		return nil
	case errors.Is(err, app.ErrJobTenantMismatch):
		return river.JobCancel(err)
	}
	return err
}
