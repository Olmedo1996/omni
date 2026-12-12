// Package contacts is the public API of the contacts module (spec 0007): the customers of a
// company, their identities per channel connection, notes, blocking and history. Other
// modules import only this package.
package contacts

import (
	"log/slog"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Olmedo1996/omni/internal/modules/contacts/app"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/ratelimit"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// ConnectionInfo is the provider and label of a channel connection.
type ConnectionInfo = app.ConnectionInfo

// ConnectionLookup resolves connections for the identities of a contact. The module that
// owns connections is not imported here: bootstrap implements it (plan §6).
type ConnectionLookup = app.ConnectionLookup

// RateLimiter spends one event of a policy for a value.
type RateLimiter = app.RateLimiter

// Deps are what the module needs.
type Deps struct {
	Pool        *pgxpool.Pool
	Logger      *slog.Logger
	Identity    *identity.Module
	Connections ConnectionLookup
	Limiter     RateLimiter
	Clock       clock.Clock
}

// Module wires the contacts use cases and adapters.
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
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Users: usersAdapter{d.Identity},
		Connections: d.Connections, Limiter: d.Limiter, Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// RateLimits are the rate limit policies of the module (spec 0007 §7): creating contacts
// and writing notes, 60 per minute and person.
func RateLimits() map[string]ratelimit.Limit {
	return map[string]ratelimit.Limit{
		app.PolicyCreate: {Rate: 60, Period: time.Minute},
		app.PolicyNote:   {Rate: 60, Period: time.Minute},
	}
}

// Mount registers the contacts HTTP routes on r, behind the API middlewares. The contract
// has no contacts routes yet: each task that adds some (T7a onward) mounts them here.
func (m *Module) Mount(_ chi.Router) {}
