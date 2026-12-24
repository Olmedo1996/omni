package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/conversations/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
)

// ReactArgs queue the send of the company's reaction to one message (spec 0045).
type ReactArgs struct {
	Tenant  uuid.UUID `json:"tenant_id"`
	Message uuid.UUID `json:"message_id"`
}

var _ jobs.TenantArgs = ReactArgs{}

// Kind is the job kind.
func (ReactArgs) Kind() string { return "conversations.send_reaction" }

// TenantID is the company of the message.
func (a ReactArgs) TenantID() uuid.UUID { return a.Tenant }

// InsertOpts bounds the attempts. The job is not unique on purpose: River keeps a finished
// job running for a moment, and a unique job queued then would be dropped with the change.
// Each change queues one; a job that finds the reaction already sent does nothing, and a
// reaction sent twice is the same reaction.
func (ReactArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: MaxAttempts}
}

var _ app.ReactionEnqueuer = Enqueuer{}

// EnqueueReaction inserts the job in the transaction of ctx.
func (e Enqueuer) EnqueueReaction(ctx context.Context, tenantID, messageID uuid.UUID) error {
	if e.Jobs == nil {
		return errors.New("conversations: no jobs client to enqueue the reaction")
	}
	_, err := e.Jobs.InsertTx(ctx, ReactArgs{Tenant: tenantID, Message: messageID}, nil)
	return err
}

// ReactionSender is what the worker needs (*app.Service).
type ReactionSender interface {
	SendReaction(ctx context.Context, tenantID, messageID uuid.UUID) error
	GiveUpReaction(ctx context.Context, tenantID, messageID uuid.UUID) error
}

// AddReactionWorker registers the worker that sends the company's reactions.
func AddReactionWorker(ws *jobs.Workers, s ReactionSender) { jobs.AddWorker(ws, &reactWorker{s: s}) }

type reactWorker struct {
	river.WorkerDefaults[ReactArgs]
	s ReactionSender
}

// Work sends the reaction. On the last attempt it is marked failed so the agent sees it.
func (w *reactWorker) Work(ctx context.Context, job *river.Job[ReactArgs]) error {
	err := w.s.SendReaction(ctx, job.Args.Tenant, job.Args.Message)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, domain.ErrJobTenantMismatch):
		return river.JobCancel(err)
	case job.Attempt >= job.MaxAttempts:
		return w.s.GiveUpReaction(ctx, job.Args.Tenant, job.Args.Message)
	}
	return err
}
