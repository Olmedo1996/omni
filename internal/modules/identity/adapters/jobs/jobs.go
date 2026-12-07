// Package jobs adapts the identity email use case to River: job args, the Enqueuer that
// inserts them in the caller's transaction and the workers.
package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/identity/app"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// MaxAttempts of an email job: with River's backoff, 8 attempts span about a day.
const MaxAttempts = 8

// emailArgs are the args of the email jobs: the user and the locale, never a token. Only
// user_id is part of the uniqueness: one pending job per (kind, user) whatever the
// locale. Global jobs (no tenant), allowed by spec 0002.
type emailArgs struct {
	UserID uuid.UUID `json:"user_id" river:"unique"`
	Locale string    `json:"locale"`
}

// pendingStates: unique while the job has not finished. Completed jobs are left out so a
// later request (a resend tomorrow) enqueues again. River requires the first four.
var pendingStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateScheduled, rivertype.JobStateRetryable,
}

func emailOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue: jobs.QueueEmail, MaxAttempts: MaxAttempts,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: pendingStates},
	}
}

// SendVerificationArgs enqueue the confirmation email.
type SendVerificationArgs emailArgs

// Kind is the job kind.
func (SendVerificationArgs) Kind() string { return "identity.send_verification_email" }

// InsertOpts puts the job in the email queue, unique per user while pending.
func (SendVerificationArgs) InsertOpts() river.InsertOpts { return emailOpts() }

// SendAccountExistsArgs enqueue the "you already have an account" email.
type SendAccountExistsArgs emailArgs

// Kind is the job kind.
func (SendAccountExistsArgs) Kind() string { return "identity.send_account_exists" }

// InsertOpts puts the job in the email queue, unique per user while pending.
func (SendAccountExistsArgs) InsertOpts() river.InsertOpts { return emailOpts() }

// SendPasswordResetArgs enqueue the password reset email.
type SendPasswordResetArgs emailArgs

// Kind is the job kind.
func (SendPasswordResetArgs) Kind() string { return "identity.send_password_reset" }

// InsertOpts puts the job in the email queue, unique per user while pending.
func (SendPasswordResetArgs) InsertOpts() river.InsertOpts { return emailOpts() }

// SendFinishSignupArgs enqueue the "choose your password" email of a sign-up on an
// unconfirmed account.
type SendFinishSignupArgs emailArgs

// Kind is the job kind.
func (SendFinishSignupArgs) Kind() string { return "identity.send_finish_signup" }

// InsertOpts puts the job in the email queue, unique per user while pending.
func (SendFinishSignupArgs) InsertOpts() river.InsertOpts { return emailOpts() }

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Enqueuer implements app.Enqueuer.
type Enqueuer struct{ Jobs Inserter }

var _ app.Enqueuer = Enqueuer{}

// EnqueueEmail inserts the job of kind in the transaction of ctx.
// Without a jobs client (a process built without one) it fails, and the request answers
// 503, instead of panicking.
func (e Enqueuer) EnqueueEmail(ctx context.Context, kind app.EmailKind, userID uuid.UUID, locale string) error {
	if e.Jobs == nil {
		return errors.New("identity: no jobs client to enqueue the email")
	}
	a := emailArgs{UserID: userID, Locale: locale}
	var args river.JobArgs
	switch kind {
	case app.EmailVerification:
		args = SendVerificationArgs(a)
	case app.EmailAccountExists:
		args = SendAccountExistsArgs(a)
	case app.EmailPasswordReset:
		args = SendPasswordResetArgs(a)
	case app.EmailFinishSignup:
		args = SendFinishSignupArgs(a)
	default:
		return fmt.Errorf("identity: unknown email kind %q", kind)
	}
	_, err := e.Jobs.InsertTx(ctx, args, nil)
	return err
}

// Sender is the email use case as the workers need it (*app.Service).
type Sender interface {
	SendEmail(ctx context.Context, kind app.EmailKind, userID uuid.UUID, locale string) error
}

func work(ctx context.Context, s Sender, kind app.EmailKind, a emailArgs) error {
	err := s.SendEmail(ctx, kind, a.UserID, a.Locale)
	if errors.Is(err, app.ErrNothingToSend) {
		return nil
	}
	return err
}

type verificationWorker struct {
	river.WorkerDefaults[SendVerificationArgs]
	s Sender
}

func (w *verificationWorker) Work(ctx context.Context, job *river.Job[SendVerificationArgs]) error {
	return work(ctx, w.s, app.EmailVerification, emailArgs(job.Args))
}

type accountExistsWorker struct {
	river.WorkerDefaults[SendAccountExistsArgs]
	s Sender
}

func (w *accountExistsWorker) Work(ctx context.Context, job *river.Job[SendAccountExistsArgs]) error {
	return work(ctx, w.s, app.EmailAccountExists, emailArgs(job.Args))
}

type passwordResetWorker struct {
	river.WorkerDefaults[SendPasswordResetArgs]
	s Sender
}

func (w *passwordResetWorker) Work(ctx context.Context, job *river.Job[SendPasswordResetArgs]) error {
	return work(ctx, w.s, app.EmailPasswordReset, emailArgs(job.Args))
}

type finishSignupWorker struct {
	river.WorkerDefaults[SendFinishSignupArgs]
	s Sender
}

func (w *finishSignupWorker) Work(ctx context.Context, job *river.Job[SendFinishSignupArgs]) error {
	return work(ctx, w.s, app.EmailFinishSignup, emailArgs(job.Args))
}

// AddEmailWorkers registers the email workers.
func AddEmailWorkers(ws *jobs.Workers, s Sender) {
	jobs.AddWorker(ws, &verificationWorker{s: s})
	jobs.AddWorker(ws, &accountExistsWorker{s: s})
	jobs.AddWorker(ws, &passwordResetWorker{s: s})
	jobs.AddWorker(ws, &finishSignupWorker{s: s})
}
