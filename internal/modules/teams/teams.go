// Package teams is the public API of the teams module (spec 0019): groups of people of a
// company that conversations are handed to. Other modules import only this package.
package teams

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	teamshttp "github.com/Olmedo1996/omni/internal/modules/teams/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/teams/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/teams/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Deps are what the module needs.
type Deps struct {
	Pool     *pgxpool.Pool
	Logger   *slog.Logger
	Tenancy  *tenancy.Module
	Identity *identity.Module
	Clock    clock.Clock
}

// Module wires the team use cases and adapters.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Tenants: tenantsAdapter{d.Tenancy}, Users: usersAdapter{d.Identity},
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// The methods below are for other modules. They run in the transaction of ctx, are scoped
// to its company and check no permission.

// Exists reports whether the team exists in the company.
func (m *Module) Exists(ctx context.Context, team uuid.UUID) (bool, error) {
	return m.svc.Exists(ctx, team)
}

// IsMember reports whether the person belongs to the team.
func (m *Module) IsMember(ctx context.Context, team, user uuid.UUID) (bool, error) {
	return m.svc.IsMember(ctx, team, user)
}

// IDsOf returns the teams the person belongs to (never nil).
func (m *Module) IDsOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.IDsOf(ctx, user)
}

// NamesOf returns the names of the teams among ids that exist (spec 0064).
func (m *Module) NamesOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	return m.svc.NamesOf(ctx, ids)
}

// AutoAssign reports whether automatic assignment shares the conversations of the team
// among its members, and who they are (spec 0027). It runs in the transaction of ctx.
func (m *Module) AutoAssign(ctx context.Context, team uuid.UUID) (bool, []uuid.UUID, error) {
	return m.svc.AutoAssign(ctx, team)
}

// Mount registers the teams HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(teamshttp.BodyLimit)
		teamshttp.HandlerWithOptions(teamshttp.NewStrictHandlerWithOptions(
			teamshttp.NewServer(m.svc), nil, teamshttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), teamshttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}
