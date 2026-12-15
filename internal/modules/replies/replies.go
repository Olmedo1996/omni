// Package replies is the public API of the canned replies and macros module (spec 0024):
// texts an agent inserts with "/" and named lists of actions applied to a conversation in
// one go. Other modules import only this package.
package replies

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/contacts"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/identity"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	rjobs "github.com/Olmedo1996/omni/internal/modules/replies/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/replies/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/replies/app"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	"github.com/Olmedo1996/omni/internal/platform/clock"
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

// AddWorkers registers the daily purge of macro applications.
func (m *Module) AddWorkers(ws *jobs.Workers) { rjobs.AddPurgeWorker(ws, m.svc, m.logger) }

// PurgeApplications deletes the macro applications older than 30 days of every company and
// returns how many (the daily job calls it).
func (m *Module) PurgeApplications(ctx context.Context) (int64, error) {
	return m.svc.PurgeApplications(ctx)
}

// PeriodicJobs are the module's scheduled jobs: the daily purge of macro applications.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{rjobs.PurgePeriodicJob()} }
