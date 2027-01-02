// Package privacy is the public API of the sensitive data module (spec 0066): the company's
// rules that hide card numbers, secrets, tax and bank ids and its own patterns, and Redact,
// which other modules call before they store a text. Other modules import only this package.
package privacy

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	privacyhttp "github.com/Olmedo1996/omni/internal/modules/privacy/adapters/http"
	privacyjobs "github.com/Olmedo1996/omni/internal/modules/privacy/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/privacy/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/privacy/app"
	"github.com/Olmedo1996/omni/internal/modules/privacy/domain"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Kinds of hidden data, as messages list them.
const (
	KindCard   = domain.KindCard
	KindManual = domain.KindManual
	// KindRetention marks a message whose files went with the retention (spec 0085).
	KindRetention = "retention"
)

// Deps are what the module needs.
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Limiter app.Limiter
	Clock   clock.Clock
}

// Module wires the use cases and adapters of sensitive data.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Reviews: postgres.Repo{}, Retention: postgres.Repo{},
		Limiter: d.Limiter, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the privacy HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(privacyhttp.BodyLimit)
		privacyhttp.HandlerWithOptions(privacyhttp.NewStrictHandlerWithOptions(
			privacyhttp.NewServer(m.svc), nil, privacyhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), privacyhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// RateLimits are the rate limit policies of spec 0066 §7: trying rules, 60 per minute and person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.RatePolicy: {Rate: 60, Period: time.Minute}}
}

// Redact hides the sensitive data of the company of ctx in the plain texts and in the HTML
// documents, in place, and returns the kinds it found, without repeats. It runs in the
// transaction of ctx (it reads the rules there), so a text is never stored before its rules
// were applied: an error means the caller must not store it.
func (m *Module) Redact(ctx context.Context, plain []*string, html []*string) ([]string, error) {
	rs, err := m.svc.Rules(ctx)
	if err != nil {
		return nil, err
	}
	var kinds []string
	for _, p := range plain {
		if p == nil || *p == "" {
			continue
		}
		out, k := rs.Apply(*p)
		*p = out
		kinds = domain.Merge(kinds, k)
	}
	for _, h := range html {
		if h == nil || *h == "" {
			continue
		}
		out, k := rs.ApplyHTML(*h)
		*h = out
		kinds = domain.Merge(kinds, k)
	}
	return kinds, nil
}

// RedactFunc hides, with the rules a review read, the data in a batch (spec 0066 §4.6).
type RedactFunc = app.RedactFunc

// ReviewPage is what one batch of a stage of the history review read and changed.
type ReviewPage = app.ReviewPage

// ReviewSource reads the stages of the history review: the conversations, channels and ai
// modules, wired in bootstrap.
type ReviewSource = app.ReviewSource

// Inserter enqueues the job of the history review (*jobs.Client).
type Inserter = privacyjobs.Inserter

// Stages of the history review.
const (
	StageMessages = app.StageMessages
	StageReceipts = app.StageReceipts
	StageReadings = app.StageReadings
)

// UseReview connects the sources the history review reads and the jobs client that runs it.
func (m *Module) UseReview(src ReviewSource, j Inserter) {
	m.svc.UseReview(src, privacyjobs.Enqueuer{Jobs: j})
}

// RetentionTarget deletes what the retention takes (spec 0085): the conversations module,
// wired in bootstrap.
type RetentionTarget = app.RetentionTarget

// UseRetention connects the module that deletes what the retention takes.
func (m *Module) UseRetention(t RetentionTarget) { m.svc.UseRetention(t) }

// PeriodicJobs are the module's scheduled jobs: the daily retention (spec 0085).
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{privacyjobs.RetentionPeriodicJob()}
}

// AddWorkers registers the worker of the history review.
func (m *Module) AddWorkers(ws *jobs.Workers) { privacyjobs.AddWorkers(ws, m.svc) }

// MergeKinds joins two lists of kinds without repeats.
func MergeKinds(a, b []string) []string { return domain.Merge(a, b) }

// authAdapter: the rules are for administrators (privacy.manage).
type authAdapter struct{}

func (authAdapter) Authorize(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermPrivacyManage) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}
