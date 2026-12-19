// Package analytics is the public API of the reports module (spec 0033): live numbers, the
// summary, series and tables of a range of days, and each person's own metrics. Facts come
// from triggers in the same transaction as each change; the rollup job recomputes the daily
// aggregates. Other modules import only this package.
package analytics

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/analytics/adapters/http"
	ajobs "github.com/Olmedo1996/omni/internal/modules/analytics/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/analytics/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/analytics/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// WorkingTime counts the business seconds of an inbox (the automations module).
type WorkingTime = app.WorkingTime

// Deps are what the module needs.
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Limiter RateLimiter
	// Hours is nil in processes that never roll up (the API): every span counts whole.
	Hours WorkingTime
	Clock clock.Clock
}

// Module wires the use cases and adapters of reports.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{Timeout: app.DefaultTimeout},
		Hours: d.Hours, Limiter: d.Limiter, Clock: d.Clock, Logger: d.Logger,
	})}
}

// RateLimits are the rate limit policies of the module (§7): 60 reports a minute per person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.PolicyReports: {Rate: 60, Period: time.Minute}}
}

// Mount registers the reports HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		http.HandlerWithOptions(http.NewStrictHandlerWithOptions(
			http.NewServer(m.svc), nil, http.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), http.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the rollup.
func (m *Module) AddWorkers(ws *jobs.Workers) { ajobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the module's scheduled jobs: the rollup every 30 s.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{ajobs.RollupPeriodicJob()} }

// Rollup recomputes now the days with facts not rolled up yet (tests and the job).
func (m *Module) Rollup(ctx context.Context) (int, error) { return m.svc.Rollup(ctx) }

// authAdapter checks reports.read, or only membership for «Mis métricas».
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) Reports(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermReportsRead) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

func (authAdapter) Member(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermTenantRead)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}
