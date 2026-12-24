// Package jobs runs the operator checks of spec 0047 on River (ops.check every five minutes)
// and sends their alert emails (ops.send_alert) to the operator's address.
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
)

// CheckArgs runs every check of the installation (global: no company).
type CheckArgs struct{}

// Kind is the job kind.
func (CheckArgs) Kind() string { return "ops.check" }

// SendAlertArgs is one alert email. The address is not in the args: it comes from
// OPS_ALERT_EMAIL when the job runs, so the job table holds no address.
type SendAlertArgs struct {
	Check  string      `json:"check"`
	Alert  domain.Kind `json:"alert"`
	Detail string      `json:"detail"`
}

// Kind is the job kind.
func (SendAlertArgs) Kind() string { return "ops.send_alert" }

// Checker is the use case (*app.Service).
type Checker interface {
	Check(ctx context.Context) ([]domain.Result, error)
}

type checkWorker struct {
	river.WorkerDefaults[CheckArgs]
	c Checker
}

func (w *checkWorker) Work(ctx context.Context, _ *river.Job[CheckArgs]) error {
	_, err := w.c.Check(ctx)
	return err
}

type sendWorker struct {
	river.WorkerDefaults[SendAlertArgs]
	sender mail.Sender
	to     string
	locale string
	logger *slog.Logger
}

func (w *sendWorker) Work(ctx context.Context, job *river.Job[SendAlertArgs]) error {
	if w.to == "" {
		// OPS_ALERT_EMAIL was removed after the job was queued.
		return nil
	}
	msg := Render(w.locale, w.to, job.Args)
	if err := w.sender.Send(ctx, msg); err != nil {
		return fmt.Errorf("ops: send alert: %w", err)
	}
	w.logger.InfoContext(ctx, "ops alert sent", slog.String("check", job.Args.Check), slog.String("kind", string(job.Args.Alert)))
	return nil
}

// AddWorkers registers the workers. to is OPS_ALERT_EMAIL ("" sends nothing).
func AddWorkers(ws *jobs.Workers, c Checker, sender mail.Sender, to, locale string, logger *slog.Logger) {
	jobs.AddWorker(ws, &checkWorker{c: c})
	jobs.AddWorker(ws, &sendWorker{sender: sender, to: to, locale: locale, logger: logger})
}

// CheckEvery is how often the checks run: a problem is told at most this late.
const CheckEvery = 5 * time.Minute

// CheckPeriodicJob runs the checks every CheckEvery and once when the leader starts.
func CheckPeriodicJob() *river.PeriodicJob {
	return river.NewPeriodicJob(river.PeriodicInterval(CheckEvery),
		func() (river.JobArgs, *river.InsertOpts) { return CheckArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
}

// Inserter queues jobs in the transaction of ctx (*jobs.Client).
type Inserter interface {
	InsertTx(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}
