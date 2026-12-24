// Package ops is the public API of the operator checks of an installation (spec 0047): the
// periodic check of jobs, WAL archive and backups, the alert emails to OPS_ALERT_EMAIL, the
// backup record of backup.sh and the status of omni ops status. Other packages import only
// this one.
package ops

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	ojobs "github.com/Olmedo1996/omni/internal/modules/ops/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/ops/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/ops/app"
	"github.com/Olmedo1996/omni/internal/modules/ops/domain"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/mail"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter queues jobs in the transaction of ctx (*jobs.Client).
type Inserter = ojobs.Inserter

// Result is one check now.
type Result = domain.Result

// States of a check.
const (
	StateOK      = domain.StateOK
	StateFailing = domain.StateFailing
)

// Deps are what the module needs. Jobs and Mail are nil for the cli role (status and
// backup record only); AlertEmail empty sends no email.
type Deps struct {
	Pool       *pgxpool.Pool
	Logger     *slog.Logger
	Jobs       Inserter
	Mail       mail.Sender
	AlertEmail string
	// AlertLocale is es or en.
	AlertLocale string
	Clock       clock.Clock
}

// Module wires the use cases and adapters.
type Module struct {
	svc *app.Service
	d   Deps
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	var alerter app.Alerter
	if d.Jobs != nil && d.AlertEmail != "" {
		alerter = queue{d.Jobs}
	}
	return &Module{d: d, svc: app.NewService(app.Deps{
		Repo: postgres.Repo{}, Alerter: alerter, Tx: tx.NewRunner(d.Pool, d.Logger), Clock: d.Clock, Logger: d.Logger,
	})}
}

// AddWorkers registers the check and the alert email.
func (m *Module) AddWorkers(ws *jobs.Workers) {
	ojobs.AddWorkers(ws, m.svc, m.d.Mail, m.d.AlertEmail, m.d.AlertLocale, m.d.Logger)
}

// PeriodicJobs are the module's scheduled jobs: the checks every five minutes.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{ojobs.CheckPeriodicJob()} }

// Check runs the checks now (tests and the job).
func (m *Module) Check(ctx context.Context) ([]Result, error) { return m.svc.Check(ctx) }

// Status evaluates the checks without saving anything.
func (m *Module) Status(ctx context.Context) ([]Result, error) { return m.svc.Status(ctx) }

// RecordBackup saves the result of a backup.sh run.
func (m *Module) RecordBackup(ctx context.Context, ok bool, bytes int64) error {
	return m.svc.RecordBackup(ctx, ok, bytes)
}

// queue implements app.Alerter with River.
type queue struct{ jobs ojobs.Inserter }

func (q queue) QueueAlert(ctx context.Context, check string, kind domain.Kind, detail string) error {
	_, err := q.jobs.InsertTx(ctx, ojobs.SendAlertArgs{Check: check, Alert: kind, Detail: detail}, nil)
	return err
}
