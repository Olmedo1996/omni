// Package catalog is the public API of the catalog and orders module (spec 0067): the
// company's products and currency, and orders of a conversation that are sent with their
// summary and marked paid. Other modules import only this package.
package catalog

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	chttp "github.com/Olmedo1996/omni/internal/modules/catalog/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/catalog/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/catalog/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Webhooks is the outgoing webhooks of spec 0043 (webhooks.Publisher).
type Webhooks = app.Webhooks

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Clock         clock.Clock
	Conversations *conversations.Module
	Webhooks      Webhooks
}

// Module wires the use cases and adapters of the catalog.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Conversations: conversationsAdapter{m: d.Conversations}, Webhooks: d.Webhooks,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		chttp.HandlerWithOptions(chttp.NewStrictHandlerWithOptions(
			chttp.NewServer(m.svc), nil, chttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), chttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// authAdapter checks the permissions of spec 0067 §3.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID, ManagesOrders: m.Can(tenancy.PermOrdersManage)}, nil
}

func (a authAdapter) Read(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Write(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsWrite)
}

func (a authAdapter) ManageCatalog(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermCatalogManage)
}

// conversationsAdapter adapts the conversations module to the orders.
type conversationsAdapter struct{ m *conversations.Module }

func (c conversationsAdapter) Visible(ctx context.Context, id uuid.UUID) (app.Conversation, bool, error) {
	conv, ok, err := c.m.Visible(ctx, id)
	if err != nil || !ok {
		return app.Conversation{}, ok, err
	}
	return app.Conversation{ID: conv.ID, ContactID: conv.ContactID, InboxID: conv.InboxID}, true, nil
}

func (c conversationsAdapter) SendOrder(ctx context.Context, conversation uuid.UUID, text, clientID string) (uuid.UUID, string, error) {
	return c.m.SendOrder(ctx, conversation, text, clientID)
}

func (c conversationsAdapter) OrderEvent(ctx context.Context, conversation uuid.UUID, kind string, order uuid.UUID, number int64, actor *uuid.UUID, at time.Time) error {
	return c.m.OrderEvent(ctx, conversations.OrderLine{Conversation: conversation, Kind: kind, Order: order, Number: number, Actor: actor, At: at})
}
