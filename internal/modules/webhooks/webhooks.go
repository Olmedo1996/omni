// Package webhooks is the public API of the outgoing webhooks module (spec 0043, part 2): the
// webhooks of a company, the deliveries of the events they hear, signed and retried, and their
// history. Other modules import only this package.
package webhooks

import (
	"context"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/Olmedo1996/omni/internal/modules/tenancy"
	whttp "github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/http"
	wjobs "github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/jobs"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/postgres"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/adapters/send"
	"github.com/Olmedo1996/omni/internal/modules/webhooks/app"
	"github.com/Olmedo1996/omni/internal/platform/clock"
	"github.com/Olmedo1996/omni/internal/platform/httpx"
	"github.com/Olmedo1996/omni/internal/platform/id"
	"github.com/Olmedo1996/omni/internal/platform/jobs"
	"github.com/Olmedo1996/omni/internal/platform/tx"
)

// Inserter enqueues jobs in the transaction of the context (*jobs.Client).
type Inserter = wjobs.Inserter

// Sealer seals and opens the signing secrets (*credcrypt.Keyring).
type Sealer = app.Sealer

// Sender posts deliveries; tests pass their own, the default checks the address.
type Sender = app.Sender

// Alerts tells the administrators that a webhook was paused.
type Alerts = app.Alerts

// Inboxes says whether an inbox is of the company of ctx.
type Inboxes = app.Inboxes

// Deps are what the module needs.
type Deps struct {
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	// Keyring seals the signing secrets; nil leaves the module unable to create webhooks.
	Keyring Sealer
	// Jobs queues the tries; nil where no event is published.
	Jobs   Inserter
	Alerts Alerts
	// Inboxes checks the inboxes a webhook filters by; nil accepts any.
	Inboxes Inboxes
	// Sender is nil for the real one (send.New).
	Sender Sender
	// AllowPrivateNetwork posts to private networks (WEBHOOK_ALLOW_PRIVATE_NETWORK).
	AllowPrivateNetwork bool
	Clock               clock.Clock
}

// Module wires the use cases and adapters of webhooks.
type Module struct {
	svc    *app.Service
	logger *slog.Logger
}

// New wires the module.
func New(d Deps) *Module {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	sender := d.Sender
	if sender == nil {
		sender = send.New(d.AllowPrivateNetwork)
	}
	return &Module{logger: d.Logger, svc: app.NewService(app.Deps{
		Auth: authAdapter{}, Tx: tx.NewRunner(d.Pool, d.Logger), Repo: postgres.Repo{}, Sealer: d.Keyring,
		Sender: sender, Enqueuer: wjobs.Enqueuer{Jobs: d.Jobs}, Inboxes: d.Inboxes, Alerts: d.Alerts, AllowPrivate: d.AllowPrivateNetwork,
		Clock: d.Clock, IDs: id.Random{}, Logger: d.Logger,
	})}
}

// Mount registers the panel routes on r, behind the API middlewares.
func (m *Module) Mount(r chi.Router) {
	r.Group(func(r chi.Router) {
		whttp.HandlerWithOptions(whttp.NewStrictHandlerWithOptions(
			whttp.NewServer(m.svc), nil, whttp.StrictHTTPServerOptions{
				RequestErrorHandlerFunc:  httpx.RequestErrorHandler,
				ResponseErrorHandlerFunc: httpx.ResponseErrorHandler(m.logger),
			}), whttp.ChiServerOptions{BaseRouter: r, ErrorHandlerFunc: httpx.RequestErrorHandler})
	})
}

// AddWorkers registers the jobs: each try of a delivery and the purge.
func (m *Module) AddWorkers(ws *jobs.Workers) { wjobs.AddWorkers(ws, m.svc) }

// PeriodicJobs are the module's scheduled jobs: the daily purge of old deliveries.
func PeriodicJobs() []*river.PeriodicJob { return []*river.PeriodicJob{wjobs.PurgePeriodicJob()} }

// Purge deletes the old deliveries now (tests; the job does it otherwise).
func (m *Module) Purge(ctx context.Context) (int64, error) { return m.svc.Purge(ctx) }

// Publisher is what other modules call to tell webhooks about an event, in the transaction
// of the change. It fits the Webhooks ports of conversations, contacts and csat.
type Publisher struct{ svc *app.Service }

// Publisher returns the publisher of the module.
func (m *Module) Publisher() Publisher { return Publisher{m.svc} }

// Wants says whether an active webhook of the company of ctx hears event.
func (p Publisher) Wants(ctx context.Context, event string) (bool, error) {
	return p.svc.Wants(ctx, event)
}

// Publish stores and queues the deliveries of an event of inbox (uuid.Nil: of no inbox).
func (p Publisher) Publish(ctx context.Context, event string, inbox uuid.UUID, data any) error {
	return p.svc.Publish(ctx, app.Event{Kind: event, InboxID: inbox, Data: data})
}

// Contacts adapts the publisher to the contacts module, whose events have no inbox.
func (p Publisher) Contacts() ContactsPublisher { return ContactsPublisher{p} }

// ContactsPublisher is the publisher for contacts.
type ContactsPublisher struct{ p Publisher }

// Wants implements contacts.Webhooks.
func (c ContactsPublisher) Wants(ctx context.Context, event string) (bool, error) {
	return c.p.Wants(ctx, event)
}

// Publish implements contacts.Webhooks.
func (c ContactsPublisher) Publish(ctx context.Context, event string, data any) error {
	return c.p.Publish(ctx, event, uuid.Nil, data)
}

// authAdapter checks integrations.manage (spec 0043 §3).
type authAdapter struct{}

func (authAdapter) Manage(ctx context.Context) (app.Actor, error) {
	m, err := tenancy.Authorize(ctx, tenancy.PermIntegrationsManage)
	if err != nil {
		return app.Actor{}, err
	}
	return app.Actor{TenantID: m.TenantID, UserID: m.UserID}, nil
}
