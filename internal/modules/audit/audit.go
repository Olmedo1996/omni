// Package audit is the public API of the audit log module (spec 0050): administrators read
// and export who changed what in the company's settings. Writing is
// internal/platform/audit.Record, called by each module in the transaction of its change.
// Other modules import only this package.
package audit

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	audithttp "github.com/Olmedo1996/omni/internal/modules/audit/adapters/http"
	ajobs "github.com/Olmedo1996/omni/internal/modules/audit/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/audit/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/audit/app"
	"github.com/Olmedo1996/omni/internal/modules/audit/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// RateLimits are the limits of the module, keyed by policy: 60 reads a minute per person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.PolicyRead: {Rate: 60, Period: time.Minute}}
}

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// Limiter applies the per-person limit; nil allows everything (tests).
	Limiter RateLimiter
	// RetentionDays is AUDIT_RETENTION_DAYS; 0 means 365.
	RetentionDays int
	Now           func() time.Time
}

// Module wires the use cases and adapters of the audit log.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, svc: app.New(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Limiter: d.Limiter,
		Retention: domain.Retention(d.RetentionDays), Now: d.Now, Logger: d.Logger,
	})}
}

// Mount registers the audit routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		audithttp.HandlerWithOptions(audithttp.NewStrictHandlerWithOptions(
			audithttp.NewServer(m.svc), nil, audithttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), audithttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the purge job.
func (m *Module) AddWorkers(ws *jobs.Workers) { ajobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the daily retention purge.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{ajobs.PurgePeriodicJob()} }

// Purge runs the retention purge now (tests; the job does it otherwise).
func (m *Module) Purge(ctx context.Context) (int64, error) { return m.svc.Purge(ctx) }

// authAdapter checks audit.read (admins).
type authAdapter struct{}

func (authAdapter) Read(ctx context.Context) (uuid.UUID, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermAuditRead)
	if err != nil {
		return uuid.Nil, err
	}
	return m.UserID, nil
}
