// Package inboxes is the public API of the inboxes module (spec 0008): inboxes, their
// members and settings, and the connection each one listens on. Other modules import only
// this package.
package inboxes

import (
	"github.com/riverqueue/river"

	"context"
	"log/slog"
	"time"

	inboxjobs "github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/platform/jobs"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	inboxeshttp "github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/http"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Types other modules use.
type (
	// Inbox is an inbox of a company.
	Inbox = domain.Inbox
	// Policy is the reply policy and reopen window of an inbox.
	Policy = domain.Policy
	// ReplyPolicy says who may answer a conversation.
	ReplyPolicy = domain.ReplyPolicy
	// Assignment is told about changes that matter to automatic assignment (spec 0027).
	Assignment = app.Assignment
)

// The reply policies.
const (
	ReplyOpen         = domain.ReplyOpen
	ReplyAssigneeOnly = domain.ReplyAssigneeOnly
)

// StyleFriendly shows the agent's name in outgoing email (spec 0022).
const StyleFriendly = domain.StyleFriendly

// ErrNotFound means the inbox does not exist for the company.
var ErrNotFound = domain.ErrNotFound

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// Deps are what the module needs.
type Deps struct {
	Pool         *pgxpool.Pool
	Logger       *slog.Logger
	Tenancy      *tenancy.Module
	Identity     *identity.Module
	Integrations *integrations.Module
	Limiter      RateLimiter
	Clock        clock.Clock
}

// Module wires the inboxes use cases and adapters.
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
		Connections: d.Integrations, Limiter: d.Limiter, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// The methods below are for other modules. They run in the transaction of ctx, are scoped
// to its company and check no permission.

// Get returns an inbox, archived or not.
func (m *Module) Get(ctx context.Context, id uuid.UUID) (Inbox, error) {
	return m.svc.GetInbox(ctx, id)
}

// LockForAssignment returns the inbox and takes the lock that automatic assignments of the
// inbox take turns on (spec 0027), in the transaction of ctx.
func (m *Module) LockForAssignment(ctx context.Context, id uuid.UUID) (Inbox, error) {
	return m.svc.LockForAssignment(ctx, id)
}

// ByConnection returns the inbox a connection feeds.
func (m *Module) ByConnection(ctx context.Context, connectionID uuid.UUID) (Inbox, error) {
	return m.svc.ByConnection(ctx, connectionID)
}

// IsMember reports whether the person was added to the inbox. An administrator who was
// not added is not a member: only explicit members count for assignment.
func (m *Module) IsMember(ctx context.Context, inbox, user uuid.UUID) (bool, error) {
	return m.svc.IsMember(ctx, inbox, user)
}

// MemberUserIDs returns the people added to the inbox.
func (m *Module) MemberUserIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.MemberUserIDs(ctx, inbox)
}

// VisibleIDs returns the inboxes a person may see conversations of: all of them for an
// administrator, the ones they belong to otherwise.
func (m *Module) VisibleIDs(ctx context.Context, user uuid.UUID, admin bool) ([]uuid.UUID, error) {
	return m.svc.VisibleIDs(ctx, user, admin)
}

// Policy returns the reply policy and the reopen window of an inbox.
func (m *Module) Policy(ctx context.Context, inbox uuid.UUID) (Policy, error) {
	return m.svc.Policy(ctx, inbox)
}

// AutoAssignMemberIDs returns the members who receive conversations automatically (spec 0027).
func (m *Module) AutoAssignMemberIDs(ctx context.Context, inbox uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.AutoAssignMemberIDs(ctx, inbox)
}

// AutoAssignInboxesOf returns the inboxes that assign automatically to the person.
func (m *Module) AutoAssignInboxesOf(ctx context.Context, user uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.AutoAssignInboxesOf(ctx, user)
}

// AutoAssignInboxIDs returns the inboxes of the company that assign automatically.
func (m *Module) AutoAssignInboxIDs(ctx context.Context) ([]uuid.UUID, error) {
	return m.svc.AutoAssignInboxIDs(ctx)
}

// UseAssignment sets who is told about changes that matter to automatic assignment.
// Bootstrap calls it once the modules that react exist.
func (m *Module) UseAssignment(a Assignment) { m.svc.UseAssignment(a) }

// Spec 0044: mailboxes connected with Google and Microsoft.
type (
	// EmailOAuth is the installation's OAuth apps for mailboxes (bootstrap adapts it).
	EmailOAuth = app.EmailOAuth
	// OAuthGrant is what a person allowed at the provider.
	OAuthGrant = app.OAuthGrant
)

// Errors an EmailOAuth.Exchange returns.
var (
	ErrOAuthNoRefresh = app.ErrOAuthNoRefresh
	ErrOAuthNoEmail   = app.ErrOAuthNoEmail
)

// UseEmailOAuth sets the OAuth apps and the public origin of the app (APP_PUBLIC_URL),
// where the provider sends the browser back.
func (m *Module) UseEmailOAuth(o EmailOAuth, publicOrigin string) {
	m.svc.UseEmailOAuth(o, publicOrigin)
}

// AddWorkers registers the module's jobs (the daily purge of sign-in attempts).
func (m *Module) AddWorkers(ws *jobs.Workers) { inboxjobs.AddWorkers(ws, m.svc, m.logger) }

// PeriodicJobs are the module's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob { return inboxjobs.PeriodicJobs() }

// RateLimits are the rate limit policies of the module (spec 0008 decision 13): creating
// and reconnecting call the provider, 10 per hour and company.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{app.PolicyConnect: {Rate: 10, Period: time.Hour}}
}

// Mount registers the inboxes HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(inboxeshttp.BodyLimit)
		inboxeshttp.HandlerWithOptions(inboxeshttp.NewStrictHandlerWithOptions(
			inboxeshttp.NewServer(m.svc), nil, inboxeshttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), inboxeshttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}
