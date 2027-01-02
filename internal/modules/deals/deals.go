// Package deals is the public API of the sales pipeline module (spec 0060): pipelines with
// their stages, the Kanban board, and deals of a contact that move through the stages. Other
// modules import only this package.
package deals

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	dhttp "github.com/Olmedo1996/omni/internal/modules/deals/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/deals/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/deals/app"
	"github.com/Olmedo1996/omni/internal/modules/realtime"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	ptenancy "github.com/Olmedo1996/omni/internal/platform/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Clock  clock.Clock
}

// Module wires the use cases and adapters of the sales pipeline.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Publisher: publisher{},
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Webhooks is the outgoing webhooks module's publisher (spec 0077).
type Webhooks = app.Webhooks

// StageChange is a deal of a conversation that moved to another stage (spec 0077).
type StageChange = app.StageChange

// Automator is the automation rules module, told about the stage changes (spec 0077).
type Automator = app.Automator

// UseWebhooks connects the outgoing webhooks: deal events (spec 0077).
func (m *Module) UseWebhooks(w Webhooks) { m.svc.UseWebhooks(w) }

// UseAutomator connects the automation rules: the event deal_stage_changed (spec 0077).
func (m *Module) UseAutomator(a Automator) { m.svc.UseAutomator(a) }

// Mount registers the routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		dhttp.HandlerWithOptions(dhttp.NewStrictHandlerWithOptions(
			dhttp.NewServer(m.svc), nil, dhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), dhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// authAdapter checks the permissions of spec 0060 §3.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermDealsRead)
}

func (a authAdapter) Write(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermDealsWrite)
}

func (a authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermDealsManage)
}

// publisher announces deals.changed to every member of the company of ctx at commit.
type publisher struct{}

func (publisher) DealsChanged(ctx context.Context) error {
	tenant, ok := ptenancy.TenantID(ctx)
	if !ok {
		return ptenancy.ErrNoTenant
	}
	return realtime.Publish(ctx, realtime.Event{Type: realtime.DealsChanged, TenantID: tenant})
}
