// Package replies is the public API of the canned replies and macros module (spec 0024):
// texts an agent inserts with "/" and named lists of actions applied to a conversation in
// one go. Other modules import only this package.
package replies

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	replieshttp "github.com/Olmedo1996/omni/internal/modules/replies/adapters/http"
	rjobs "github.com/Olmedo1996/omni/internal/modules/replies/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/replies/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/replies/domain"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Tenancy       *tenancy.Module
	Identity      *identity.Module
	Teams         *teams.Module
	Contacts      *contacts.Module
	Inboxes       *inboxes.Module
	Conversations *conversations.Module
	Clock         clock.Clock
}

// Module wires the use cases and adapters of canned replies and macros.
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
		Tenants:       tenantsAdapter{d.Tenancy},
		References:    referencesAdapter{teams: d.Teams, tenancy: d.Tenancy},
		Directory:     directoryAdapter{contacts: d.Contacts, inboxes: d.Inboxes, identity: d.Identity},
		Conversations: conversationsAdapter{d.Conversations},
		Clock:         d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the replies and macros HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(replieshttp.BodyLimit)
		replieshttp.HandlerWithOptions(replieshttp.NewStrictHandlerWithOptions(
			replieshttp.NewServer(m.svc), nil, replieshttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), replieshttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the daily purge of macro applications.
func (m *Module) AddWorkers(ws *jobs.Workers) { rjobs.AddPurgeWorker(ws, m.svc, m.logger) }

// PurgeApplications deletes the macro applications older than 30 days of every company and
// returns how many (the daily job calls it).
func (m *Module) PurgeApplications(ctx context.Context) (int64, error) {
	return m.svc.PurgeApplications(ctx)
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of macro applications.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{rjobs.PurgePeriodicJob()} }

// Texts of automation rules use the variables of replies and macros (spec 0031).

// CheckVariables returns the first name between {{ }} that is not a known variable, or "".
func CheckVariables(text string) string { return domain.CheckVariables(text) }

// UsedVariables returns the known variables a text uses, each once, in order.
func UsedVariables(text string) []string { return domain.UsedVariables(text) }

// RenderVariables replaces every known variable with its value; one without a value becomes
// empty.
func RenderVariables(text, contactName, contactEmail, contactPhone, agentName, inboxName, number string) string {
	return domain.RenderBlank(text, domain.NewValues(contactName, contactEmail, contactPhone, agentName, inboxName, number))
}
