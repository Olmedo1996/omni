// Package search is the public API of the search module (spec 0032): conversations,
// messages and contacts, bounded to the company and the inboxes the person may see, with a
// time limit per query. Read only: it owns no table, only indexes. Other modules import
// only this package.
package search

import (
	"context"
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	searchhttp "github.com/Olmedo1996/omni/internal/modules/search/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/search/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/search/app"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// Deps are what the module needs.
type Deps struct {
	Pool    *pgxpool.Pool
	Logger  *slog.Logger
	Inboxes *inboxes.Module
	Limiter RateLimiter
	// Timeout is SEARCH_TIMEOUT; 0 means 3 s.
	Timeout time.Duration
}

// Module wires the use cases and adapters of search.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Timeout <= 0 {
		d.Timeout = app.DefaultTimeout
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Inboxes: inboxesAdapter{d.Inboxes},
		Repo: postgres.Repo{Timeout: d.Timeout}, Limiter: d.Limiter, Timeout: d.Timeout, Logger: d.Logger,
	})}
}

// RateLimits are the rate limit policies of the module (§6): 30 searches a minute per person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.PolicySearch: {Rate: 30, Period: time.Minute}}
}

// Mount registers the search HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		searchhttp.HandlerWithOptions(searchhttp.NewStrictHandlerWithOptions(
			searchhttp.NewServer(m.svc), nil, searchhttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), searchhttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// authAdapter checks the read permission of each kind of result.
type authAdapter struct{}

var _ app.Authorizer = authAdapter{}

func (authAdapter) actor(ctx context.Context, p tenancy.Permission) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, p) // returns an *httpx.Error as is
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{
		TenantID: m.TenantID, UserID: m.UserID, Admin: m.Role == tenancy.RoleAdmin, Scope: string(m.ConversationScope()),
	}, nil
}

func (a authAdapter) Conversations(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermConversationsRead)
}

func (a authAdapter) Contacts(ctx context.Context) (app.Actor, error) {
	return a.actor(ctx, tenancy.PermContactsRead)
}

// inboxesAdapter is the app.Inboxes port over the inboxes module: the same inboxes the
// conversation list shows.
type inboxesAdapter struct{ m *inboxes.Module }

func (a inboxesAdapter) VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error) {
	return a.m.VisibleIDs(ctx, user, admin)
}
