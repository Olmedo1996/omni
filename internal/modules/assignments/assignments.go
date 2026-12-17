// Package assignments is the public API of the automatic assignment module (spec 0027): the
// availability of each person, the job that hands the waiting conversations of an inbox to
// the members who can take them, and the queue screen. Other modules import only this package.
package assignments

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	asghttp "github.com/Olmedo1996/omni/internal/modules/assignments/adapters/http"
	asgjobs "github.com/Olmedo1996/omni/internal/modules/assignments/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/assignments/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/assignments/app"
	"github.com/Olmedo1996/omni/internal/modules/conversations"
	"github.com/Olmedo1996/omni/internal/modules/inboxes"
	"github.com/Olmedo1996/omni/internal/modules/teams"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of ctx (*jobs.Client).
type Inserter = asgjobs.Inserter

// Deps are what the module needs.
type Deps struct {
	Pool          *pgxpool.Pool
	Logger        *slog.Logger
	Conversations *conversations.Module
	Inboxes       *inboxes.Module
	Teams         *teams.Module
	// Jobs enqueues the assignment job; nil leaves the queues to the sweep of the worker.
	Jobs  Inserter
	Clock clock.Clock
}

// Module wires the use cases and adapters of automatic assignment.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	var enq app.Enqueuer = noEnqueuer{}
	if d.Jobs != nil {
		enq = asgjobs.Enqueuer{Jobs: d.Jobs}
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{},
		Conversations: conversationsAdapter{d.Conversations},
		Inboxes:       inboxesAdapter{d.Inboxes},
		Teams:         d.Teams,
		Enqueuer:      enq, Clock: d.Clock, Logger: d.Logger,
	})}
}

// Mount registers the availability and queue HTTP routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(asghttp.BodyLimit)
		asghttp.HandlerWithOptions(asghttp.NewStrictHandlerWithOptions(
			asghttp.NewServer(m.svc), nil, asghttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), asghttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the assignment job and the sweep.
func (m *Module) AddWorkers(ws *jobs.Workers) { asgjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the sweep of the waiting queues.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{asgjobs.SweepPeriodicJob()}
}

// RunInbox hands out the waiting conversations of an inbox (the job and tests call it).
func (m *Module) RunInbox(ctx context.Context, tenant, inbox uuid.UUID) error {
	return m.svc.RunInbox(ctx, tenant, inbox)
}

// Sweep enqueues the job of every inbox with waiting conversations (the periodic job).
func (m *Module) Sweep(ctx context.Context) error { return m.svc.Sweep(ctx) }

// Trigger enqueues the job of the inbox, in the transaction of ctx, when it assigns
// automatically; freed is a person who may now take more, whose other inboxes are enqueued
// too (conversations calls it).
func (m *Module) Trigger(ctx context.Context, inbox uuid.UUID, freed *uuid.UUID) error {
	return m.svc.Trigger(ctx, inbox, freed)
}

// KeepsOwner reports whether the owner of a conversation reopened by its contact keeps it.
func (m *Module) KeepsOwner(ctx context.Context, inbox, owner uuid.UUID) (bool, error) {
	return m.svc.KeepsOwner(ctx, inbox, owner)
}

// Seen records that the people have the app open, in the transaction of ctx (the realtime
// gateway calls it).
func (m *Module) Seen(ctx context.Context, users []uuid.UUID) error { return m.svc.Seen(ctx, users) }

// Receiving returns which of the people are online and connected now, in the transaction of
// ctx (spec 0028).
func (m *Module) Receiving(ctx context.Context, users []uuid.UUID) ([]uuid.UUID, error) {
	return m.svc.Receiving(ctx, users)
}

// AutoAssignEnabled is told by inboxes when an inbox can hand out more.
func (m *Module) AutoAssignEnabled(ctx context.Context, inbox uuid.UUID) error {
	return m.svc.AutoAssignEnabled(ctx, inbox)
}

// MemberRemoved is told by inboxes when a person leaves an inbox.
func (m *Module) MemberRemoved(ctx context.Context, inbox, user uuid.UUID) error {
	return m.svc.MemberRemoved(ctx, inbox, user)
}

var (
	_ conversations.Assigner = (*Module)(nil)
	_ inboxes.Assignment     = (*Module)(nil)
)
