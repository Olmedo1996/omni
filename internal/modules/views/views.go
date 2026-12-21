// Package views is the public API of the saved views module (spec 0038): named filters of the
// inbox and of the contacts list, personal or shared with the company. Other modules import only
// this package.
package views

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	viewshttp "github.com/Olmedo1996/omni/internal/modules/views/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/views/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/views/app"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Deps are what the module needs.
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Tenancy *tenancy.Module
	Limiter app.Limiter
	Clock   clock.Clock
}

// Module wires the use cases and adapters of saved views.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Tenants: d.Tenancy,
		Limiter: d.Limiter, Publisher: publisher{}, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the views HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(viewshttp.BodyLimit)
		viewshttp.HandlerWithOptions(viewshttp.NewStrictHandlerWithOptions(
			viewshttp.NewServer(m.svc), nil, viewshttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), viewshttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// RateLimits are the rate limit policies of spec 0038 §7: changing views, 30 per minute and
// person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.RatePolicy: {Rate: 30, Period: time.Minute}}
}

// authAdapter: every member keeps views (conversations.read); sharing needs attributes.manage.
type authAdapter struct{}

func (authAdapter) Authorize(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermConversationsRead) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role.Can(tenancy.PermAttributesManage)}, nil
}

// publisher announces views.changed to every member of the company of ctx at commit.
type publisher struct{}

func (publisher) ViewsChanged(ctx context.Context) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{Type: realtime.ViewsChanged, TenantID: tenant})
}
