// Package inboxes is the public API of the inboxes module (spec 0008): inboxes, their
// members and settings, and the connection each one listens on. Other modules import only
// this package.
package inboxes

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/app"
	"github.com/Olmedo1996/omni/internal/modules/inboxes/domain"
	"github.com/Olmedo1996/omni/internal/modules/integrations"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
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
)

// The reply policies.
const (
	ReplyOpen         = domain.ReplyOpen
	ReplyAssigneeOnly = domain.ReplyAssigneeOnly
)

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
	svc *app.Service
}

// New wires the module.
func New(d Deps) *Module {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Module{svc: app.NewService(app.Deps{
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

// Policy returns the reply policy and the reopen window of an inbox.
func (m *Module) Policy(ctx context.Context, inbox uuid.UUID) (Policy, error) {
	return m.svc.Policy(ctx, inbox)
}
